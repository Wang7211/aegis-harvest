package pkg

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	protocol "github.com/fabrictrace/mpbft"
)

type ConsensusSnapshot struct {
	Type            string                         `json:"type"`
	Channel         string                         `json:"channel"`
	Node            uint64                         `json:"node"`
	Height          uint64                         `json:"height"`
	View            uint64                         `json:"view"`
	Quorum          int                            `json:"quorum"`
	ConfigHash      string                         `json:"configHash"`
	Election        protocol.Election              `json:"election"`
	Scores          []protocol.Reputation          `json:"scores"`
	EpochScores     []protocol.Reputation          `json:"epochScores,omitempty"`
	ElectionWeights map[uint64]uint64              `json:"electionWeights,omitempty"`
	Dimensions      map[uint64]protocol.Dimensions `json:"dimensions,omitempty"`
}
type ConsensusNode struct {
	ID     uint64 `json:"id"`
	Online bool   `json:"online"`
	Height uint64 `json:"height,omitempty"`
	View   uint64 `json:"view,omitempty"`
}
type ConsensusObservation struct {
	Nodes    []ConsensusNode    `json:"nodes"`
	Online   int                `json:"online"`
	Agreeing []uint64           `json:"agreeing"`
	Snapshot *ConsensusSnapshot `json:"snapshot,omitempty"`
	Message  string             `json:"message,omitempty"`
}

// ObserveConsensus is read-only. The client uses an Orderer administration TLS
// identity, which the native transport permits only to GET public information.
// Each server certificate is pinned to the trusted on-chain identity roster.
func ObserveConsensus(ctx context.Context, config *ConsensusConfig) ConsensusObservation {
	result := ConsensusObservation{Nodes: make([]ConsensusNode, len(config.Members))}
	for i, node := range config.Members {
		result.Nodes[i].ID = node.ID
	}
	if config.Type != "mpbft" {
		return result
	}
	root := fabricEnv("CONSENSUS_CRYPTO_PATH", "/app/network/organizations/ordererOrganizations/example.com")
	pair, err := tls.LoadX509KeyPair(filepath.Join(root, "users/Admin@example.com/tls/client.crt"), filepath.Join(root, "users/Admin@example.com/tls/client.key"))
	if err != nil {
		result.Message = "节点观测凭据暂不可用"
		return result
	}
	pem, err := os.ReadFile(filepath.Join(root, "tlsca/tlsca.example.com-cert.pem"))
	if err != nil {
		result.Message = "节点观测暂不可用"
		return result
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		result.Message = "节点观测暂不可用"
		return result
	}
	expected := map[string][]byte{}
	for _, node := range config.Members {
		host, port, e := net.SplitHostPort(node.Endpoint)
		if e != nil || port != "7080" || host != ordererHost(node.ID) {
			result.Message = "节点地址与已知部署不匹配"
			return result
		}
		cert, e := parseCertificate(node.TLSCertificate)
		if e != nil {
			result.Message = "节点 TLS 身份无效"
			return result
		}
		expected[host] = cert.Raw
	}
	transport := &http.Transport{MaxIdleConns: 16, MaxIdleConnsPerHost: 1, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}, RootCAs: roots, VerifyConnection: func(state tls.ConnectionState) error {
		raw, ok := expected[state.ServerName]
		if !ok || len(state.PeerCertificates) == 0 || !bytes.Equal(state.PeerCertificates[0].Raw, raw) {
			return errors.New("ordering TLS identity mismatch")
		}
		return nil
	}}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 2500 * time.Millisecond}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	snapshots := make([]*ConsensusSnapshot, len(config.Members))
	var wait sync.WaitGroup
	slots := make(chan struct{}, 8)
	for i, node := range config.Members {
		wait.Add(1)
		go func(i int, node ConsensusMember) {
			defer wait.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+node.Endpoint+"/mpbft/"+channelName+"?status=1", nil)
			if err != nil {
				return
			}
			response, err := client.Do(request)
			if err != nil {
				return
			}
			defer response.Body.Close()
			if response.StatusCode != 200 {
				return
			}
			var snapshot ConsensusSnapshot
			if err = json.NewDecoder(io.LimitReader(response.Body, 512<<10)).Decode(&snapshot); err != nil {
				return
			}
			if snapshot.Type != "mpbft" || snapshot.Channel != channelName || snapshot.Node != node.ID || snapshot.ConfigHash != config.ConfigHash || snapshot.Quorum != config.Quorum || snapshot.Election.Sequence != snapshot.Height || len(snapshot.Scores) != len(config.Members) {
				return
			}
			snapshot.Dimensions = map[uint64]protocol.Dimensions{}
			for _, score := range snapshot.Scores {
				snapshot.Dimensions[score.ID] = score.Dimensions()
			}
			if len(snapshot.EpochScores) == len(config.Members) {
				snapshot.ElectionWeights = map[uint64]uint64{}
				for _, score := range snapshot.EpochScores {
					snapshot.ElectionWeights[score.ID] = score.Weight()
				}
			}
			result.Nodes[i] = ConsensusNode{ID: node.ID, Online: true, Height: snapshot.Height, View: snapshot.View}
			snapshots[i] = &snapshot
		}(i, node)
	}
	wait.Wait()
	groups := map[string][]int{}
	for i, snapshot := range snapshots {
		if snapshot == nil {
			continue
		}
		result.Online++
		// Node identity is deliberately excluded: agreement compares committed
		// scores and the same election context across distinct pinned TLS servers.
		key, _ := json.Marshal(struct {
			Height              uint64
			Hash                string
			Election            protocol.Election
			Scores, EpochScores []protocol.Reputation
			Weights             map[uint64]uint64
		}{snapshot.Height, snapshot.ConfigHash, snapshot.Election, snapshot.Scores, snapshot.EpochScores, snapshot.ElectionWeights})
		groups[string(key)] = append(groups[string(key)], i)
	}
	for _, indices := range groups {
		sample := snapshots[indices[0]]
		if len(indices) >= config.Quorum && (result.Snapshot == nil || sample.Height > result.Snapshot.Height) {
			result.Snapshot = sample
			result.Agreeing = nil
			for _, index := range indices {
				result.Agreeing = append(result.Agreeing, result.Nodes[index].ID)
			}
		}
	}
	sort.Slice(result.Agreeing, func(i, j int) bool { return result.Agreeing[i] < result.Agreeing[j] })
	if result.Snapshot == nil {
		result.Message = "节点状态正在同步，尚未取得法定节点的一致观测"
	}
	return result
}
func ordererHost(id uint64) string {
	if id == 1 {
		return "orderer.example.com"
	}
	return fmt.Sprintf("orderer%d.example.com", id)
}
