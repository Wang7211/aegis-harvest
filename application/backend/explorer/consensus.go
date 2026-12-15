package explorer

import (
	"backend/pkg"
	"context"
	protocol "github.com/fabrictrace/mpbft"
	"sync"
	"time"
)

// Cache only a public, immutable observation. Serialize refreshes so anonymous
// browser polling cannot multiply the sixteen-node TLS fan-out.
type consensusCache struct {
	mu      sync.Mutex
	checked time.Time
	data    any
}

func (s *Service) consensus(ctx context.Context) (any, error) {
	s.consensusState.mu.Lock()
	defer s.consensusState.mu.Unlock()
	if s.consensusState.data != nil && time.Since(s.consensusState.checked) < 5*time.Second {
		return s.consensusState.data, nil
	}
	reader, err := pkg.OpenLedgerReader()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	config, proof, err := reader.Consensus(ctx)
	if err != nil {
		return nil, err
	}
	observation := pkg.ObserveConsensus(ctx, config)
	data := map[string]any{"config": config, "proof": proof, "observation": observation, "checkedAt": time.Now().UTC().Format(time.RFC3339), "scoring": map[string]any{"weights": protocol.DimensionWeights(), "initial": protocol.InitialReputation, "maximum": protocol.MaxReputation}}
	s.consensusState.checked = time.Now()
	s.consensusState.data = data
	return data, nil
}
