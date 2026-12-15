package mpbft

import "sort"

const InitialReputation int64 = 100
const MaxReputation int64 = 10000

// Observations are derived from authenticated certificates, never from a local
// wall clock or product-quality decisions. Missing votes are not Byzantine proof.
type Observation struct {
	Prepared      bool   `json:"prepared"`
	Committed     bool   `json:"committed"`
	Proposed      bool   `json:"proposed"`
	Transactions  uint64 `json:"transactions"`
	Opportunities uint64 `json:"opportunities"`
	ProvenFault   bool   `json:"provenFault"`
}
type Reputation struct {
	ID                       uint64 `json:"id"`
	Score                    int64  `json:"score"`
	Streak                   uint64 `json:"streak"`
	LastBehavior             int    `json:"lastBehavior"`
	Rounds                   uint64 `json:"rounds"`
	SuccessfulRounds         uint64 `json:"successfulRounds"`
	ParticipatedRounds       uint64 `json:"participatedRounds"`
	Faults                   uint64 `json:"faults"`
	VerifiedTransactions     uint64 `json:"verifiedTransactions"`
	TransactionOpportunities uint64 `json:"transactionOpportunities"`
}
type Dimensions struct {
	History       uint64 `json:"history"`
	Participation uint64 `json:"participation"`
	Honesty       uint64 `json:"honesty"`
	Transactions  uint64 `json:"transactions"`
}

// DimensionWeights is the explicitly documented v1 engineering profile.
func DimensionWeights() Dimensions { return Dimensions{35, 25, 30, 10} }

func (r Reputation) Dimensions() Dimensions {
	if r.Rounds == 0 {
		return Dimensions{100, 100, 100, 100}
	}
	honesty := uint64(100)
	if r.Faults > 0 {
		if r.Faults >= 4 {
			honesty = 0
		} else {
			honesty -= 25 * r.Faults
		}
	}
	transaction := uint64(100)
	if r.TransactionOpportunities > 0 {
		transaction = 100 * r.VerifiedTransactions / r.TransactionOpportunities
		if transaction > 100 {
			transaction = 100
		}
	}
	return Dimensions{100 * r.SuccessfulRounds / r.Rounds, 100 * r.ParticipatedRounds / r.Rounds, honesty, transaction}
}
func (r Reputation) Weight() uint64 {
	if r.Score <= 0 {
		return 0
	}
	d := r.Dimensions()
	// Fixed integer normalization is an explicit engineering profile; the paper
	// leaves the combination of the four observable dimensions unspecified.
	w := DimensionWeights()
	grade := w.History*d.History + w.Participation*d.Participation + w.Honesty*d.Honesty + w.Transactions*d.Transactions
	weight := uint64(r.Score) * grade / 10000
	if weight == 0 {
		return 1
	}
	return weight
}
func (r *Reputation) Apply(o Observation) {
	r.Rounds++
	if o.Committed {
		r.SuccessfulRounds++
	}
	if o.Prepared || o.Committed {
		r.ParticipatedRounds++
	}
	r.VerifiedTransactions += o.Transactions
	r.TransactionOpportunities += o.Opportunities
	behavior := 0
	if o.ProvenFault {
		behavior = -1
		r.Faults++
	} else if o.Committed {
		behavior = 1
	}
	if behavior == 0 {
		r.Streak = 0
		r.LastBehavior = 0
		return
	}
	if behavior == r.LastBehavior {
		r.Streak++
	} else {
		r.Streak = 1
	}
	r.LastBehavior = behavior
	// Paper equations (1)-(2): linear per-round increments, quadratic cumulative
	// growth for a continuing streak. This is deliberately not called exponential.
	r.Score += int64(behavior) * int64(r.Streak)
	if r.Score < 0 {
		r.Score = 0
	}
	if r.Score > MaxReputation {
		r.Score = MaxReputation
	}
}
func InitialScores(c Config) []Reputation {
	out := make([]Reputation, 0, len(c.Members))
	for _, m := range c.Members {
		out = append(out, Reputation{ID: m.ID, Score: InitialReputation})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
