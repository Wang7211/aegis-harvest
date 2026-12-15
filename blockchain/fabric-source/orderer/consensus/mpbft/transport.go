// SPDX-License-Identifier: Apache-2.0
package mpbft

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
	"strconv"
	"strings"
	"sync"
	"time"

	protocol "github.com/fabrictrace/mpbft"
	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	ab "github.com/hyperledger/fabric-protos-go/orderer"
	"github.com/hyperledger/fabric/common/flogging"
	"github.com/hyperledger/fabric/orderer/common/localconfig"
	"github.com/hyperledger/fabric/orderer/consensus"
)

var logger = flogging.MustGetLogger("orderer.consensus.mpbft")

type Consenter struct {
	mu     sync.RWMutex
	chains map[string]*Chain
	secret LocalSecret
	conf   *localconfig.TopLevel
	client *http.Client
	server *http.Server
	once   sync.Once
	err    error
}
type packet struct {
	Channel string            `json:"channel"`
	Message *protocol.Message `json:"message,omitempty"`
	Request *request          `json:"request,omitempty"`
}
type request struct {
	Envelope []byte `json:"envelope"`
	Config   bool   `json:"config"`
	Relayed  bool   `json:"relayed,omitempty"`
}

func New(conf *localconfig.TopLevel) *Consenter {
	c := &Consenter{conf: conf, chains: map[string]*Chain{}}
	// Load node secrets only when opening its first configured channel.
	return c
}
func (c *Consenter) initialize() error {
	c.once.Do(func() {
		name := os.Getenv("MPBFT_SECRET_FILE")
		if name == "" {
			c.err = errors.New("MPBFT_SECRET_FILE is required")
			return
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			c.err = err
			return
		}
		if err = json.Unmarshal(raw, &c.secret); err != nil {
			c.err = err
			return
		}
		pair, err := tls.LoadX509KeyPair(c.conf.General.TLS.Certificate, c.conf.General.TLS.PrivateKey)
		if err != nil {
			c.err = err
			return
		}
		roots := x509.NewCertPool()
		paths := append(append([]string{}, c.conf.General.TLS.RootCAs...), c.conf.General.TLS.ClientRootCAs...)
		paths = append(paths, c.conf.General.Cluster.RootCAs...)
		for _, p := range paths {
			b, e := os.ReadFile(p)
			if e != nil {
				c.err = e
				return
			}
			if !roots.AppendCertsFromPEM(b) {
				c.err = fmt.Errorf("invalid TLS CA %s", p)
				return
			}
		}
		tc := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}, RootCAs: roots, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert}
		c.client = &http.Client{Transport: &http.Transport{TLSClientConfig: tc.Clone(), MaxIdleConns: 128, MaxIdleConnsPerHost: 4, ResponseHeaderTimeout: 3 * time.Second}, Timeout: 5 * time.Second}
		addr := os.Getenv("MPBFT_LISTEN_ADDRESS")
		if addr == "" {
			addr = "0.0.0.0:7080"
		}
		listener, e := net.Listen("tcp", addr)
		if e != nil {
			c.err = e
			return
		}
		c.server = &http.Server{Handler: http.HandlerFunc(c.serve), TLSConfig: tc, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10}
		go func() {
			if e := c.server.Serve(tls.NewListener(listener, tc)); e != nil && e != http.ErrServerClosed {
				logger.Errorf("MP-PBFT transport failed: %s", e)
			}
		}()
	})
	return c.err
}
func (c *Consenter) HandleChain(s consensus.ConsenterSupport, _ *cb.Metadata) (consensus.Chain, error) {
	if err := c.initialize(); err != nil {
		return nil, err
	}
	m, err := decodeMetadata(s.SharedConfig().ConsensusMetadata())
	if err != nil {
		return nil, err
	}
	if m.Protocol.Channel != s.ChannelID() {
		return nil, errors.New("MP-PBFT channel mismatch")
	}
	if err = c.validateLocal(m); err != nil {
		return nil, err
	}
	chain, err := newChain(c, s, m, filepath.Join(c.conf.FileLedger.Location, "mpbft", s.ChannelID(), "journal.json"))
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.chains[s.ChannelID()] = chain
	c.mu.Unlock()
	return chain, nil
}
func (c *Consenter) RemoveInactiveChainRegistry() {}
func (c *Consenter) memberFromConsensus(raw []byte) (bool, error) {
	ct := &ab.ConsensusType{}
	if err := proto.Unmarshal(raw, ct); err != nil {
		return false, err
	}
	if ct.Type != "mpbft" {
		return false, errors.New("not an MP-PBFT channel")
	}
	if err := c.initialize(); err != nil {
		return false, err
	}
	m, err := decodeMetadata(ct.Metadata)
	if err != nil {
		return false, err
	}
	_, ok := m.IdentityFor(c.secret.ID)
	return ok, nil
}
func (c *Consenter) serve(w http.ResponseWriter, r *http.Request) {
	channel := strings.TrimPrefix(r.URL.Path, "/mpbft/")
	c.mu.RLock()
	chain := c.chains[channel]
	c.mu.RUnlock()
	if chain == nil {
		http.Error(w, "unknown channel", 404)
		return
	}
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "client certificate required", 401)
		return
	}
	id := uint64(0)
	for _, n := range chain.metadata.Nodes {
		cert, _ := certificate(n.TLSCertificate)
		if bytes.Equal(cert.Raw, r.TLS.PeerCertificates[0].Raw) {
			id = n.ID
			break
		}
	}
	if r.Method == http.MethodGet {
		// TLS already verifies the Orderer CA. Orderer administration clients
		// may read public ledger/status data; only roster nodes may POST votes.
		if r.URL.Query().Get("audit") == "latest" {
			report, err := AuditBlock(chain.support.Block(chain.support.Height()-1), chain.metadata)
			if err != nil {
				http.Error(w, "certificate unavailable", 503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(report)
			return
		}
		if number := r.URL.Query().Get("block"); number != "" {
			n, err := strconv.ParseUint(number, 10, 64)
			if err != nil {
				http.Error(w, "invalid block number", 400)
				return
			}
			block := chain.support.Block(n)
			if block == nil {
				http.Error(w, "block unavailable", 404)
				return
			}
			raw, err := proto.Marshal(block)
			if err != nil {
				http.Error(w, "marshal failed", 500)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(raw)
			return
		}
		if r.URL.Query().Get("status") == "1" {
			chain.status(w)
			return
		}
		http.Error(w, "unsupported query", 400)
		return
	}
	if id == 0 {
		http.Error(w, "not a channel member", 403)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", 405)
		return
	}
	var p packet
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&p); err != nil {
		http.Error(w, "invalid packet", 400)
		return
	}
	if p.Channel != channel || (p.Message == nil) == (p.Request == nil) {
		http.Error(w, "invalid channel/packet", 400)
		return
	}
	// Relays may retransmit the original, authenticated primary proposal; all
	// other messages must originate from the TLS peer that signed them.
	if p.Message != nil && p.Message.Sender != id {
		http.Error(w, "sender mismatch", 403)
		return
	}
	select {
	case chain.inbox <- p:
		w.WriteHeader(202)
	case <-chain.done:
		http.Error(w, "stopped", 503)
	case <-r.Context().Done():
	}
}
func (c *Consenter) send(ctx context.Context, endpoint string, p packet) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+endpoint+"/mpbft/"+p.Channel, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := c.client.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode != 202 {
		return fmt.Errorf("MP-PBFT peer returned %d", res.StatusCode)
	}
	return nil
}
