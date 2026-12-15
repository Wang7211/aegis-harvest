package mpbft

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type Election struct {
	ConfigHash string     `json:"configHash"`
	Sequence   uint64     `json:"sequence"`
	View       uint64     `json:"view"`
	Seed       string     `json:"seed"`
	Groups     [][]uint64 `json:"groups"`
	Leaders    []uint64   `json:"leaders"`
	Primary    uint64     `json:"primary"`
}
type randomStream struct {
	seed    []byte
	counter uint64
}

func (r *randomStream) Uint64() uint64 {
	r.counter++
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, r.counter)
	h := sha256.New()
	h.Write(r.seed)
	h.Write(b)
	return binary.BigEndian.Uint64(h.Sum(nil)[:8])
}
func (r *randomStream) below(n uint64) uint64 {
	if n == 0 {
		panic("empty random range")
	}
	limit := uint64(-n) % n
	for {
		v := r.Uint64()
		if v >= limit {
			return v % n
		}
	}
}
func choose(ids []uint64, scores map[uint64]Reputation, r *randomStream) uint64 {
	var sum uint64
	for _, id := range ids {
		sum += scores[id].Weight()
	}
	if sum == 0 {
		return ids[r.below(uint64(len(ids)))]
	}
	draw := r.below(sum)
	var cumulative uint64
	for _, id := range ids {
		cumulative += scores[id].Weight()
		if draw < cumulative {
			return id
		}
	}
	panic("unreachable selection")
}
func Elect(c Config, scores []Reputation, sequence, view uint64, checkpoint string) (Election, error) {
	if err := c.Validate(); err != nil {
		return Election{}, err
	}
	if len(scores) != len(c.Members) {
		return Election{}, errors.New("incomplete reputation snapshot")
	}
	byID := map[uint64]Reputation{}
	for _, r := range scores {
		if _, ok := c.Member(r.ID); !ok {
			return Election{}, errors.New("unknown reputation member")
		}
		if _, dup := byID[r.ID]; dup {
			return Election{}, errors.New("duplicate reputation member")
		}
		if r.Score < 0 || r.Score > MaxReputation {
			return Election{}, errors.New("reputation out of range")
		}
		byID[r.ID] = r
	}
	ids := make([]uint64, 0, len(c.Members))
	for _, m := range c.Members {
		ids = append(ids, m.ID)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := byID[ids[i]], byID[ids[j]]
		if a.Score == b.Score {
			return ids[i] < ids[j]
		}
		return a.Score > b.Score
	})
	groups := make([][]uint64, c.Groups)
	for i, id := range ids {
		g := i % c.Groups
		groups[g] = append(groups[g], id)
	}
	if len(c.Partitions) > 0 {
		groups = make([][]uint64, len(c.Partitions))
		for i, g := range c.Partitions {
			groups[i] = append([]uint64{}, g...)
		}
	}
	// Snapshot/checkpoint must be the same committed snapshot on all nodes. This
	// deterministic seed guarantees agreement, not unpredictable/unbiasable entropy.
	canonical := append([]Reputation{}, scores...)
	sort.Slice(canonical, func(i, j int) bool { return canonical[i].ID < canonical[j].ID })
	raw, _ := json.Marshal(canonical)
	snapshot := sha256.Sum256(raw)
	base := fmt.Sprintf("MPPBFT/ELECTION/v1|%s|%s|%x", c.Hash(), checkpoint, snapshot)
	leadersAt := func(period uint64) ([]uint64, [32]byte) {
		seed := sha256.Sum256([]byte(fmt.Sprintf("%s|group|%d", base, period)))
		stream := &randomStream{seed: seed[:]}
		leaders := make([]uint64, len(groups))
		for i, g := range groups {
			sort.Slice(g, func(a, b int) bool { return g[a] < g[b] })
			order := weightedOrder(g, byID, stream)
			leaders[i] = order[(view/uint64(c.Groups))%uint64(len(order))]
		}
		return leaders, seed
	}
	leaders, seed := leadersAt(sequence / c.GroupElectionInterval)
	// The primary keeps its role for ten rounds, even when the five-round group
	// leader rotation occurs halfway through its tenure. It is one physical member.
	primaryLeaders, _ := leadersAt((sequence / c.PrimaryElectionInterval * c.PrimaryElectionInterval) / c.GroupElectionInterval)
	primarySeed := sha256.Sum256([]byte(fmt.Sprintf("%s|primary|%d", base, sequence/c.PrimaryElectionInterval)))
	stream := &randomStream{seed: primarySeed[:]}
	order := make([]uint64, len(groups))
	for i := range order {
		order[i] = uint64(i)
	}
	for i := len(order) - 1; i > 0; i-- {
		j := int(stream.below(uint64(i + 1)))
		order[i], order[j] = order[j], order[i]
	}
	primary := primaryLeaders[order[view%uint64(len(order))]]
	return Election{c.Hash(), sequence, view, hex.EncodeToString(seed[:]), groups, leaders, primary}, nil
}

func weightedOrder(ids []uint64, scores map[uint64]Reputation, stream *randomStream) []uint64 {
	remaining := append([]uint64{}, ids...)
	out := make([]uint64, 0, len(ids))
	for len(remaining) > 0 {
		chosen := choose(remaining, scores, stream)
		out = append(out, chosen)
		for i, id := range remaining {
			if id == chosen {
				remaining = append(remaining[:i], remaining[i+1:]...)
				break
			}
		}
	}
	return out
}
