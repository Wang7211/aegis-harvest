// SPDX-License-Identifier: Apache-2.0
package mpbft

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"

	protocol "github.com/fabrictrace/mpbft"
	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	"github.com/hyperledger/fabric/common/channelconfig"
	"github.com/hyperledger/fabric/orderer/common/types"
	"github.com/hyperledger/fabric/orderer/consensus"
	"github.com/hyperledger/fabric/protoutil"
)

type batch = protocol.FabricBatch

// Keep a complete new-view proof (up to n prepared values) inside the bounded
// wire frame. Large documents belong in encrypted IPFS, not ordering messages.
const maxBatchBytes = 128 << 10
const maxConfigBytes = 256 << 10

// audit contains the agreed consensus evidence. Data lives once in Block.Data.
// The current QC is stored separately to avoid signing a circular structure.
type audit = protocol.FabricAudit
type Chain struct {
	owner             *Consenter
	support           consensus.ConsenterSupport
	metadata          Metadata
	node              *protocol.Node
	inbox             chan packet
	done              chan struct{}
	finished          chan struct{}
	stop              sync.Once
	ready             chan struct{}
	ctx               context.Context
	cancel            context.CancelFunc
	queues            map[uint64]chan packet
	pending           map[string]request
	order             []string
	proposed          bool
	started           time.Time
	progress          time.Time
	lastRecovery      time.Time
	lastFullRecovery  time.Time
	viewTimeout       time.Duration
	lastSync          time.Time
	syncPeer          int
	replaying         bool
	validatedData     map[string]bool
	validatedRequests map[string]bool
}

func newChain(owner *Consenter, s consensus.ConsenterSupport, m Metadata, path string) (*Chain, error) {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Chain{owner: owner, support: s, metadata: m, inbox: make(chan packet, 64), done: make(chan struct{}), finished: make(chan struct{}), ready: make(chan struct{}), ctx: ctx, cancel: cancel, queues: map[uint64]chan packet{}, pending: map[string]request{}, started: time.Now(), progress: time.Now()}
	first := m.Protocol.FirstSequence
	c.viewTimeout = 30 * time.Second
	reader, ok := s.(interface{ ConfigProto() *cb.Config })
	if !ok {
		cancel()
		return nil, errors.New("channel config reader unavailable")
	}
	if err := validateBlockPolicy(reader.ConfigProto(), m); err != nil {
		cancel()
		return nil, err
	}
	if first == 0 || s.Height() < first {
		cancel()
		return nil, errors.New("invalid MP-PBFT activation height")
	}
	base := s.Block(first - 1)
	if base == nil {
		cancel()
		return nil, errors.New("missing activation checkpoint")
	}
	journal := &protocol.FileJournal{Path: path}
	seq := first
	raw, err := journal.Load()
	if err != nil {
		cancel()
		return nil, err
	}
	if len(raw) > 0 {
		var st protocol.State
		if err = json.Unmarshal(raw, &st); err != nil {
			cancel()
			return nil, err
		}
		seq = st.Sequence
	}
	if seq < first || seq > s.Height() {
		cancel()
		return nil, errors.New("journal is ahead of ledger or before activation")
	}
	c.replaying = true
	c.node, err = protocol.NewNode(protocol.NodeOptions{Config: m.Protocol, ID: owner.secret.ID, PrivateKey: ed25519.PrivateKey(owner.secret.PrivateKey), GlobalSecret: owner.secret.GlobalSecret, GroupSecret: owner.secret.GroupSecret, Journal: journal, Sequence: seq, PreviousDigest: hex.EncodeToString(protoutil.BlockHeaderHash(base.Header)), ValidateData: c.validateData, FabricSign: c.signFabric, VerifyFabric: c.verifyFabric, CountTransactions: func(data []byte) uint64 { var b batch; _ = json.Unmarshal(data, &b); return uint64(len(b.Envelopes)) }})
	if err != nil {
		cancel()
		return nil, err
	}
	for seq < s.Height() {
		block := s.Block(seq)
		decision, e := c.decisionFromBlock(block)
		if e != nil {
			cancel()
			return nil, e
		}
		if e = c.node.InstallDecision(decision); e == nil {
			e = c.node.Advance()
		}
		if e != nil {
			cancel()
			return nil, fmt.Errorf("replay block %d: %w", seq, e)
		}
		seq++
	}
	c.replaying = false
	return c, nil
}
func (c *Chain) Start() {
	for _, n := range c.metadata.Nodes {
		if n.ID == c.owner.secret.ID {
			continue
		}
		queue := make(chan packet, 32)
		c.queues[n.ID] = queue
		go func(endpoint string, q <-chan packet) {
			for {
				select {
				case p := <-q:
					if e := c.owner.send(c.ctx, endpoint, p); e != nil {
						logger.Debugf("[%s] send %s: %s", c.support.ChannelID(), endpoint, e)
					}
				case <-c.done:
					return
				}
			}
		}(n.Endpoint, queue)
	}
	close(c.ready)
	go func() { defer close(c.finished); c.run() }()
	logger.Infof("[%s] MP-PBFT native ordering active: node=%d members=%d groups=%d global-quorum=%d next-block=%d", c.support.ChannelID(), c.owner.secret.ID, len(c.metadata.Nodes), c.metadata.Protocol.Groups, c.metadata.Protocol.Required(), c.support.Height())
}
func (c *Chain) stopNow() { c.stop.Do(func() { c.cancel(); close(c.done) }) }
func (c *Chain) Halt() {
	c.stopNow()
	select {
	case <-c.ready:
		<-c.finished
	default:
	}
}
func (c *Chain) Errored() <-chan struct{} { return c.done }
func (c *Chain) StatusReport() (types.ConsensusRelation, types.Status) {
	select {
	case <-c.done:
		return types.ConsensusRelationConsenter, types.StatusInactive
	default:
		return types.ConsensusRelationConsenter, types.StatusActive
	}
}
func (c *Chain) WaitReady() error {
	select {
	case <-c.ready:
		select {
		case <-c.done:
			return errors.New("MP-PBFT stopped")
		default:
			return nil
		}
	case <-c.done:
		return errors.New("MP-PBFT stopped")
	}
}
func (c *Chain) Order(env *cb.Envelope, _ uint64) error     { return c.enqueue(env, false) }
func (c *Chain) Configure(env *cb.Envelope, _ uint64) error { return c.enqueue(env, true) }
func (c *Chain) enqueue(env *cb.Envelope, config bool) error {
	raw, err := proto.Marshal(env)
	if err != nil {
		return err
	}
	limit := maxBatchBytes
	if config {
		limit = maxConfigBytes
	}
	if len(raw) > int(c.support.SharedConfig().BatchSize().AbsoluteMaxBytes) || len(raw) > limit {
		return errors.New("envelope exceeds channel batch limit")
	}
	select {
	case c.inbox <- packet{Channel: c.support.ChannelID(), Request: &request{Envelope: raw, Config: config}}:
		return nil
	case <-c.done:
		return errors.New("MP-PBFT stopped")
	}
}
func (c *Chain) election() protocol.Election {
	st := c.node.Snapshot()
	e, err := protocol.Elect(c.metadata.Protocol, st.EpochScores, st.Sequence, st.View, st.Checkpoint)
	if err != nil {
		panic(err)
	}
	return e
}
func (c *Chain) dispatch(actions []protocol.Outbound) {
	for _, a := range actions {
		for _, id := range a.To {
			msg := a.Message
			p := packet{Channel: c.support.ChannelID(), Message: &msg}
			if id == c.owner.secret.ID {
				select {
				case c.inbox <- p:
				default:
					logger.Warningf("[%s] local queue full; recovery will retry", c.support.ChannelID())
				}
				continue
			}
			select {
			case c.queues[id] <- p:
			default:
				logger.Warningf("[%s] peer %d queue full; recovery will retry", c.support.ChannelID(), id)
			}
		}
	}
}
func (c *Chain) validateRequest(r request) error {
	limit := maxBatchBytes
	if r.Config {
		limit = maxConfigBytes
	}
	if len(r.Envelope) > limit {
		return errors.New("request exceeds MP-PBFT wire-proof bound")
	}
	cacheKey := fmt.Sprintf("%d/%t/%s", c.support.Sequence(), r.Config, protocol.Digest(r.Envelope))
	if c.validatedRequests[cacheKey] {
		return nil
	}
	env := &cb.Envelope{}
	if err := proto.Unmarshal(r.Envelope, env); err != nil {
		return err
	}
	ch, err := protoutil.ChannelHeader(env)
	if err != nil {
		return err
	}
	if ch.ChannelId != c.support.ChannelID() {
		return errors.New("envelope channel mismatch")
	}
	if r.Config && ch.Type != int32(cb.HeaderType_CONFIG) {
		return errors.New("expected CONFIG envelope")
	}
	if !r.Config && (ch.Type == int32(cb.HeaderType_CONFIG) || ch.Type == int32(cb.HeaderType_CONFIG_UPDATE) || ch.Type == int32(cb.HeaderType_ORDERER_TRANSACTION)) {
		return errors.New("configuration envelope in normal batch")
	}
	if r.Config {
		// ProcessConfigMsg re-signs the outer envelope. Compare the config payload,
		// not that nondeterministic signature.
		updated, _, err := c.support.ProcessConfigMsg(env)
		if err != nil {
			return err
		}
		a := &cb.ConfigEnvelope{}
		b := &cb.ConfigEnvelope{}
		_, err = protoutil.UnmarshalEnvelopeOfType(env, cb.HeaderType_CONFIG, a)
		if err != nil {
			return err
		}
		_, err = protoutil.UnmarshalEnvelopeOfType(updated, cb.HeaderType_CONFIG, b)
		if err != nil {
			return err
		}
		if !proto.Equal(a.Config, b.Config) {
			return errors.New("stale or altered config")
		}
		if err := validateBlockPolicy(a.Config, c.metadata); err != nil {
			return err
		}
		if c.validatedRequests == nil {
			c.validatedRequests = map[string]bool{}
		}
		if len(c.validatedRequests) < 8192 {
			c.validatedRequests[cacheKey] = true
		}
		return nil
	}
	_, err = c.support.ProcessNormalMsg(env)
	if err == nil {
		if c.validatedRequests == nil {
			c.validatedRequests = map[string]bool{}
		}
		if len(c.validatedRequests) < 8192 {
			c.validatedRequests[cacheKey] = true
		}
	}
	return err
}
func (c *Chain) acceptRequest(r request) {
	if err := c.validateRequest(r); err != nil {
		logger.Warningf("[%s] rejected request: %s", c.support.ChannelID(), err)
		return
	}
	id := protocol.Digest(r.Envelope)
	if _, ok := c.pending[id]; ok {
		return
	}
	if len(c.pending) >= 4096 {
		logger.Warningf("[%s] pending request limit", c.support.ChannelID())
		return
	}
	// Idle time is not a stalled round. Start the timer with the first new
	// request, without letting further arrivals postpone an active timeout.
	if len(c.pending) == 0 && len(c.node.Snapshot().Value) == 0 {
		c.progress = time.Now()
	}
	c.pending[id] = r
	c.order = append(c.order, id)
	if !r.Relayed {
		// Disseminate a client request once. Otherwise a primary failing before
		// proposal leaves only one replica aware of work and unable to gather
		// the f+1 view-change trigger. The signed envelope is still validated
		// independently by every recipient.
		r.Relayed = true
		for node, queue := range c.queues {
			if node != c.owner.secret.ID {
				copy := r
				select {
				case queue <- packet{Channel: c.support.ChannelID(), Request: &copy}:
				default:
				}
			}
		}
	}
	primary := c.election().Primary
	if primary != c.owner.secret.ID {
		select {
		case c.queues[primary] <- packet{Channel: c.support.ChannelID(), Request: &r}:
		default:
		}
	}
}
func (c *Chain) run() {
	defer c.stopNow()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	if err := c.commit(); err != nil {
		logger.Errorf("[%s] recovery commit: %s", c.support.ChannelID(), err)
		return
	}
	for {
		select {
		case p := <-c.inbox:
			if p.Request != nil {
				c.acceptRequest(*p.Request)
			}
			if p.Message != nil {
				actions, err := c.node.Step(*p.Message)
				if err == protocol.ErrFutureSequence {
					c.requestSync(p.Message.Sender)
				} else if err != nil {
					logger.Debugf("[%s] reject %s: %s", c.support.ChannelID(), p.Message.Kind, err)
				} else {
					c.dispatch(actions)
				}
			}
			if err := c.commit(); err != nil {
				logger.Errorf("[%s] commit failed closed: %s", c.support.ChannelID(), err)
				return
			}
		case now := <-ticker.C:
			if now.Sub(c.lastSync) > 5*time.Second {
				peer := c.metadata.Nodes[c.syncPeer%len(c.metadata.Nodes)].ID
				c.syncPeer++
				c.lastSync = now
				if peer != c.owner.secret.ID {
					c.requestSync(peer)
				}
			}
			if err := c.maybePropose(now); err != nil {
				logger.Debugf("[%s] proposal deferred: %s", c.support.ChannelID(), err)
			}
			st := c.node.Snapshot()
			if (len(c.pending) > 0 || len(st.Value) > 0 || st.View > 0) && now.Sub(c.lastRecovery) > 3*time.Second {
				var actions []protocol.Outbound
				var err error
				if now.Sub(c.lastFullRecovery) >= 15*time.Second {
					actions, err = c.node.Recover()
					c.lastFullRecovery = now
				} else {
					actions, err = c.node.RecoverVotes()
				}
				if err != nil {
					logger.Errorf("MP-PBFT recovery journal: %s", err)
					return
				}
				c.dispatch(actions)
				c.lastRecovery = now
				primary := c.election().Primary
				if primary != c.owner.secret.ID {
					for _, id := range c.order {
						r := c.pending[id]
						select {
						case c.queues[primary] <- packet{Channel: c.support.ChannelID(), Request: &r}:
						default:
						}
					}
				}
			}
			// BLS verification runs on the actor; allow enough time for a full 16-node
			// round before advancing a view. No timeout is treated as proof of malice.
			timeout := c.viewTimeout * time.Duration(1+st.View/4)
			if (len(c.pending) > 0 || len(st.Value) > 0) && now.Sub(c.progress) > timeout {
				actions, err := c.node.ChangeView()
				if err != nil {
					logger.Errorf("view change: %s", err)
					return
				}
				c.proposed = false
				c.progress = now
				c.dispatch(actions)
			}
		case <-c.done:
			return
		}
	}
}
func (c *Chain) maybePropose(now time.Time) error {
	if c.proposed || len(c.pending) == 0 || c.election().Primary != c.owner.secret.ID {
		return nil
	}
	if now.Sub(c.progress) < c.support.SharedConfig().BatchTimeout() {
		return nil
	}
	bs := c.support.SharedConfig().BatchSize()
	list := [][]byte{}
	size := 0
	config := false
	for _, id := range c.order {
		r, ok := c.pending[id]
		if !ok {
			continue
		}
		if err := c.validateRequest(r); err != nil {
			delete(c.pending, id)
			continue
		}
		if r.Config {
			if len(list) > 0 {
				break
			}
			list = append(list, r.Envelope)
			config = true
			break
		}
		if len(list) > 0 && (len(list) >= int(bs.MaxMessageCount) || size+len(r.Envelope) > int(bs.PreferredMaxBytes) || size+len(r.Envelope) > maxBatchBytes) {
			break
		}
		list = append(list, r.Envelope)
		size += len(r.Envelope)
	}
	if len(list) == 0 {
		return nil
	}
	prev := c.support.Block(c.support.Height() - 1)
	data, err := json.Marshal(batch{PreviousHash: protoutil.BlockHeaderHash(prev.Header), Config: config, Envelopes: list})
	if err != nil {
		return err
	}
	value, err := c.node.BuildValue(data, nil)
	if err != nil {
		return err
	}
	out, err := c.node.Propose(value)
	if err != nil {
		return err
	}
	c.proposed = true
	c.dispatch(out)
	return nil
}
func (c *Chain) validateData(seq uint64, raw []byte) error {
	key := fmt.Sprintf("%d/%d/%s", seq, c.support.Sequence(), protocol.Digest(raw))
	if c.validatedData[key] {
		return nil
	}
	var b batch
	if err := json.Unmarshal(raw, &b); err != nil {
		return err
	}
	prev := c.support.Block(seq - 1)
	if prev == nil || !bytes.Equal(b.PreviousHash, protoutil.BlockHeaderHash(prev.Header)) {
		return errors.New("proposal previous block hash mismatch")
	}
	if len(b.Envelopes) == 0 || (b.Config && len(b.Envelopes) != 1) {
		return errors.New("invalid batch")
	}
	if c.replaying {
		return nil
	}
	bs := c.support.SharedConfig().BatchSize()
	total := 0
	seen := map[string]bool{}
	if len(b.Envelopes) > int(bs.MaxMessageCount) {
		return errors.New("too many envelopes")
	}
	for _, env := range b.Envelopes {
		key := protocol.Digest(env)
		if seen[key] {
			return errors.New("duplicate envelope in proposal")
		}
		seen[key] = true
		total += len(env)
		if len(env) > int(bs.AbsoluteMaxBytes) {
			return errors.New("envelope too large")
		}
		if err := c.validateRequest(request{Envelope: env, Config: b.Config}); err != nil {
			return err
		}
	}
	if len(b.Envelopes) > 1 && total > int(bs.PreferredMaxBytes) {
		return errors.New("batch exceeds preferred size")
	}
	limit := maxBatchBytes
	if b.Config {
		limit = maxConfigBytes
	}
	if total > limit {
		return errors.New("batch exceeds MP-PBFT wire-proof bound")
	}
	if c.validatedData == nil {
		c.validatedData = map[string]bool{}
	}
	if len(c.validatedData) < 128 {
		c.validatedData[key] = true
	}
	return nil
}
func (c *Chain) blockAndMetadata(seq uint64, raw []byte) (*cb.Block, []byte, error) {
	var value protocol.Value
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, nil, err
	}
	var b batch
	if err := json.Unmarshal(value.Data, &b); err != nil {
		return nil, nil, err
	}
	block := protoutil.NewBlock(seq, b.PreviousHash)
	block.Data = &cb.BlockData{Data: b.Envelopes}
	block.Header.DataHash = protoutil.BlockDataHash(block.Data)
	previous := c.support.Block(seq - 1)
	if previous == nil {
		return nil, nil, errors.New("missing preceding block")
	}
	last, err := protoutil.GetLastConfigIndexFromBlock(previous)
	if err != nil {
		return nil, nil, err
	}
	if b.Config {
		last = seq
	}
	value.Data = nil
	a, err := json.Marshal(audit{Version: 1, Value: value})
	if err != nil {
		return nil, nil, err
	}
	md := protoutil.MarshalOrPanic(&cb.OrdererBlockMetadata{LastConfig: &cb.LastConfig{Index: last}, ConsenterMetadata: protoutil.MarshalOrPanic(&cb.Metadata{Value: a})})
	return block, md, nil
}
func (c *Chain) signFabric(seq uint64, value []byte) ([]byte, error) {
	block, md, err := c.blockAndMetadata(seq, value)
	if err != nil {
		return nil, err
	}
	creator, err := c.support.Serialize()
	if err != nil {
		return nil, err
	}
	// Fabric's helper generates a cryptographic nonce and serializes the identity.
	sh := protoutil.MarshalOrPanic(protoutil.NewSignatureHeaderOrPanic(c.support))
	_ = creator
	signed := append(append(append([]byte{}, md...), sh...), protoutil.BlockHeaderBytes(block.Header)...)
	signature, err := c.support.Sign(signed)
	if err != nil {
		return nil, err
	}
	return proto.Marshal(&cb.MetadataSignature{SignatureHeader: sh, Signature: signature})
}
func (c *Chain) verifyFabric(v protocol.Vote, value []byte) error {
	if v.Digest != protocol.Digest(value) {
		return errors.New("Fabric vote digest mismatch")
	}
	block, md, err := c.blockAndMetadata(v.Sequence, value)
	if err != nil {
		return err
	}
	return c.metadata.VerifyFabric(v, md, protoutil.BlockHeaderBytes(block.Header))
}
func (c *Chain) commit() error {
	d := c.node.PendingDecision()
	if d == nil {
		return nil
	}
	if c.support.Height() != d.Sequence {
		return errors.New("decision does not extend durable ledger")
	}
	block, md, err := c.blockAndMetadata(d.Sequence, d.Value)
	if err != nil {
		return err
	}
	signatures := []*cb.MetadataSignature{}
	signedData := []*protoutil.SignedData{}
	for _, v := range d.Certificate.Votes {
		if err = c.verifyFabric(v, d.Value); err != nil {
			return err
		}
		sig := &cb.MetadataSignature{}
		if err = proto.Unmarshal(v.FabricSignature, sig); err != nil {
			return err
		}
		signatures = append(signatures, sig)
		sh := &cb.SignatureHeader{}
		if err = proto.Unmarshal(sig.SignatureHeader, sh); err != nil {
			return err
		}
		signedData = append(signedData, &protoutil.SignedData{Data: append(append(append([]byte{}, md...), sig.SignatureHeader...), protoutil.BlockHeaderBytes(block.Header)...), Identity: sh.Creator, Signature: sig.Signature})
	}
	if err = c.support.VerifyBlockSignature(signedData, nil); err != nil {
		return fmt.Errorf("channel BlockValidation rejected consensus signatures: %w", err)
	}
	block.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES] = protoutil.MarshalOrPanic(&cb.Metadata{Value: md, Signatures: signatures})
	qc, err := json.Marshal(d.Certificate)
	if err != nil {
		return err
	}
	block.Metadata.Metadata[cb.BlockMetadataIndex_ORDERER] = protoutil.MarshalOrPanic(&cb.Metadata{Value: qc})
	var value protocol.Value
	_ = json.Unmarshal(d.Value, &value)
	var b batch
	_ = json.Unmarshal(value.Data, &b)
	a := &cb.OrdererBlockMetadata{}
	_ = proto.Unmarshal(md, a)
	consenter := &cb.Metadata{}
	_ = proto.Unmarshal(a.ConsenterMetadata, consenter)
	if b.Config {
		c.support.WriteConfigBlock(block, consenter.Value)
	} else {
		writer, ok := c.support.(interface{ WriteBlockSync(*cb.Block, []byte) })
		if !ok {
			return errors.New("synchronous Fabric block writer unavailable")
		}
		writer.WriteBlockSync(block, consenter.Value)
	}
	if c.support.Height() != d.Sequence+1 {
		return errors.New("Fabric ledger append was not durable")
	}
	if err = c.node.Advance(); err != nil {
		return err
	}
	for _, raw := range b.Envelopes {
		delete(c.pending, protocol.Digest(raw))
	}
	// A committed configuration can invalidate other queued configuration
	// envelopes. Every replica prunes them, rather than leaving followers to
	// initiate view changes forever for work that can no longer be proposed.
	c.validatedData = nil
	c.validatedRequests = nil
	order := c.order[:0]
	for _, key := range c.order {
		if r, ok := c.pending[key]; ok {
			if err := c.validateRequest(r); err != nil {
				delete(c.pending, key)
			} else {
				order = append(order, key)
			}
		}
	}
	c.order = order
	c.proposed = false
	c.progress = time.Now()
	logger.Infof("[%s] MP-PBFT committed block=%d view=%d signers=%d BLS-bytes=%d", c.support.ChannelID(), d.Sequence, d.Certificate.View, len(d.Certificate.Votes), len(d.Certificate.Aggregate))
	return nil
}
func (c *Chain) decisionFromBlock(block *cb.Block) (protocol.Decision, error) {
	if block == nil || block.Header == nil || block.Data == nil || block.Metadata == nil {
		return protocol.Decision{}, errors.New("incomplete transferred block")
	}
	md := &cb.Metadata{}
	if err := proto.Unmarshal(block.Metadata.Metadata[cb.BlockMetadataIndex_SIGNATURES], md); err != nil {
		return protocol.Decision{}, err
	}
	om := &cb.OrdererBlockMetadata{}
	if err := proto.Unmarshal(md.Value, om); err != nil {
		return protocol.Decision{}, err
	}
	cm := &cb.Metadata{}
	if err := proto.Unmarshal(om.ConsenterMetadata, cm); err != nil {
		return protocol.Decision{}, err
	}
	var a audit
	if err := json.Unmarshal(cm.Value, &a); err != nil {
		return protocol.Decision{}, err
	}
	if a.Version != 1 {
		return protocol.Decision{}, errors.New("unknown audit version")
	}
	config := false
	env, err := protoutil.ExtractEnvelope(block, 0)
	if err != nil {
		return protocol.Decision{}, err
	}
	payload, err := protoutil.UnmarshalPayload(env.Payload)
	if err != nil {
		return protocol.Decision{}, err
	}
	if payload.Header == nil {
		return protocol.Decision{}, errors.New("missing header")
	}
	ch, err := protoutil.UnmarshalChannelHeader(payload.Header.ChannelHeader)
	if err != nil {
		return protocol.Decision{}, err
	}
	config = ch.Type == int32(cb.HeaderType_CONFIG)
	a.Value.Data, err = json.Marshal(batch{PreviousHash: block.Header.PreviousHash, Config: config, Envelopes: block.Data.Data})
	if err != nil {
		return protocol.Decision{}, err
	}
	raw, err := json.Marshal(a.Value)
	if err != nil {
		return protocol.Decision{}, err
	}
	qc := &cb.Metadata{}
	if err = proto.Unmarshal(block.Metadata.Metadata[cb.BlockMetadataIndex_ORDERER], qc); err != nil {
		return protocol.Decision{}, err
	}
	var cert protocol.Certificate
	if err = json.Unmarshal(qc.Value, &cert); err != nil {
		return protocol.Decision{}, err
	}
	if !bytes.Equal(block.Header.DataHash, protoutil.BlockDataHash(block.Data)) {
		return protocol.Decision{}, errors.New("transferred block data hash mismatch")
	}
	return protocol.Decision{Sequence: block.Header.Number, Value: raw, Certificate: cert}, nil
}
func (c *Chain) status(w http.ResponseWriter) {
	st := c.node.Snapshot()
	e, err := protocol.Elect(c.metadata.Protocol, st.EpochScores, st.Sequence, st.View, st.Checkpoint)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	sort.Slice(st.Scores, func(i, j int) bool { return st.Scores[i].ID < st.Scores[j].ID })
	weights := map[uint64]uint64{}
	for _, score := range st.EpochScores {
		weights[score.ID] = score.Weight()
	}
	dimensions := map[uint64]protocol.Dimensions{}
	for _, score := range st.Scores {
		dimensions[score.ID] = score.Dimensions()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"type": "mpbft", "channel": c.support.ChannelID(), "node": c.owner.secret.ID, "height": c.support.Height(), "view": st.View, "quorum": c.metadata.Protocol.Required(), "election": e, "scores": st.Scores, "epochScores": st.EpochScores, "electionWeights": weights, "dimensions": dimensions, "configHash": c.metadata.Protocol.Hash()})
}

// requestSync is implemented by the authenticated block transfer transport.
func (c *Chain) requestSync(from uint64) {
	n, ok := c.metadata.IdentityFor(from)
	if !ok || from == c.owner.secret.ID {
		return
	}
	for count := 0; count < 32; count++ {
		seq := c.support.Height()
		req, err := http.NewRequestWithContext(c.ctx, http.MethodGet, fmt.Sprintf("https://%s/mpbft/%s?block=%d", n.Endpoint, c.support.ChannelID(), seq), nil)
		if err != nil {
			return
		}
		res, err := c.owner.client.Do(req)
		if err != nil {
			return
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
		res.Body.Close()
		if err != nil {
			return
		}
		block := &cb.Block{}
		if err = proto.Unmarshal(raw, block); err != nil {
			return
		}
		decision, err := c.decisionFromBlock(block)
		if err != nil {
			logger.Warningf("[%s] state transfer rejected: %s", c.support.ChannelID(), err)
			return
		}
		if err = c.node.InstallDecision(decision); err != nil {
			logger.Warningf("[%s] state transfer certificate rejected: %s", c.support.ChannelID(), err)
			return
		}
		if err = c.commit(); err != nil {
			logger.Errorf("[%s] state transfer commit: %s", c.support.ChannelID(), err)
			c.stopNow()
			return
		}
	}
}

func (c *Chain) ValidateConsensusMetadata(old, next channelconfig.Orderer, newChannel bool) error {
	return c.owner.ValidateConsensusMetadata(old, next, newChannel)
}
