package mpbft

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	protocol "github.com/fabrictrace/mpbft"
	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	msppb "github.com/hyperledger/fabric-protos-go/msp"
	ab "github.com/hyperledger/fabric-protos-go/orderer"
	"github.com/hyperledger/fabric/common/channelconfig"
	"github.com/hyperledger/fabric/orderer/consensus/mocks"
	"github.com/hyperledger/fabric/protoutil"
)

type testOrderer struct {
	channelconfig.Orderer
	raw []byte
}

func (o testOrderer) ConsensusType() string       { return "mpbft" }
func (o testOrderer) ConsensusMetadata() []byte   { return o.raw }
func (o testOrderer) BatchTimeout() time.Duration { return 100 * time.Millisecond }
func (o testOrderer) BatchSize() *ab.BatchSize {
	return &ab.BatchSize{MaxMessageCount: 10, AbsoluteMaxBytes: 1 << 20, PreferredMaxBytes: 128 << 10}
}

type testSupport struct {
	*mocks.FakeConsenterSupport
	mu     sync.Mutex
	blocks []*cb.Block
	config *cb.Config
}

func (s *testSupport) ConfigProto() *cb.Config { return s.config }
func (s *testSupport) WriteBlockSync(b *cb.Block, _ []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b.Header.Number != uint64(len(s.blocks)) {
		panic("noncontiguous test ledger append")
	}
	b.Metadata.Metadata[cb.BlockMetadataIndex_LAST_CONFIG] = protoutil.MarshalOrPanic(&cb.Metadata{Value: protoutil.MarshalOrPanic(&cb.LastConfig{Index: 0})})
	s.blocks = append(s.blocks, proto.Clone(b).(*cb.Block))
}

type testIdentity struct {
	key      *ecdsa.PrivateKey
	cert     []byte
	tls      tls.Certificate
	listener net.Listener
}

func issue(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, serial int64) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "mpbft-adapter-test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// This exercises actual mutual TLS, HTTP serialization, BLS votes, durable WAL,
// and the Fabric Chain interface. Ledger/MSP support is a controlled test double;
// it is explicitly not a substitute for Docker peer/orderer acceptance.
func TestNativeChainTLSOrderingRestartAndMinority(t *testing.T) {
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-ca"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	identities := map[uint64]testIdentity{}
	keys := map[uint64]ed25519.PrivateKey{}
	m := Metadata{Version: 1, Protocol: protocol.Config{Channel: "tls-test", Epoch: 1, FirstSequence: 1, Groups: 1, GroupElectionInterval: 5, PrimaryElectionInterval: 10, Partitions: [][]uint64{{1, 2, 3, 4}}}}
	for id := uint64(1); id <= 4; id++ {
		pub, key, _ := ed25519.GenerateKey(rand.Reader)
		keys[id] = key
		signing, cert := issue(t, ca, caKey, int64(id*2+10))
		tk, tc := issue(t, ca, caKey, int64(id*2+11))
		kb, _ := x509.MarshalECPrivateKey(tk)
		pair, err := tls.X509KeyPair(tc, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}))
		if err != nil {
			t.Fatal(err)
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		identities[id] = testIdentity{signing, cert, pair, listener}
		m.Protocol.Members = append(m.Protocol.Members, protocol.Member{ID: id, Organization: "TestMSP", PublicKey: pub})
		m.Nodes = append(m.Nodes, Identity{ID: id, Endpoint: listener.Addr().String(), MSPID: "TestMSP", Certificate: cert, TLSCertificate: tc})
	}
	global, gs, err := protocol.GenerateThreshold([]uint64{1, 2, 3, 4}, 3, "tls-test/global")
	if err != nil {
		t.Fatal(err)
	}
	group, ls, err := protocol.GenerateThreshold([]uint64{1, 2, 3, 4}, 3, "tls-test/group")
	if err != nil {
		t.Fatal(err)
	}
	m.Protocol.GlobalThreshold = &global
	m.Protocol.GroupThresholds = []protocol.ThresholdPublic{group}
	raw, _ := json.Marshal(m)
	if _, err = decodeMetadata(raw); err != nil {
		t.Fatal(err)
	}
	config := &cb.Config{ChannelGroup: &cb.ConfigGroup{Groups: map[string]*cb.ConfigGroup{"Orderer": {Policies: map[string]*cb.ConfigPolicy{"BlockValidation": {Policy: BlockValidationPolicy(m)}}}}}}
	supports := map[uint64]*testSupport{}
	owners := map[uint64]*Consenter{}
	chains := map[uint64]*Chain{}
	paths := map[uint64]string{}
	for id := uint64(1); id <= 4; id++ {
		ident := identities[id]
		s := &testSupport{FakeConsenterSupport: &mocks.FakeConsenterSupport{}, config: config, blocks: []*cb.Block{protoutil.NewBlock(0, nil)}}
		s.blocks[0].Metadata.Metadata[cb.BlockMetadataIndex_LAST_CONFIG] = protoutil.MarshalOrPanic(&cb.Metadata{Value: protoutil.MarshalOrPanic(&cb.LastConfig{Index: 0})})
		s.ChannelIDReturns("tls-test")
		s.SharedConfigReturns(testOrderer{raw: raw})
		s.HeightStub = func() uint64 { s.mu.Lock(); defer s.mu.Unlock(); return uint64(len(s.blocks)) }
		s.BlockStub = func(n uint64) *cb.Block {
			s.mu.Lock()
			defer s.mu.Unlock()
			if n >= uint64(len(s.blocks)) {
				return nil
			}
			return proto.Clone(s.blocks[n]).(*cb.Block)
		}
		s.SerializeReturns(protoutil.MarshalOrPanic(&msppb.SerializedIdentity{Mspid: "TestMSP", IdBytes: ident.cert}), nil)
		s.SignStub = func(b []byte) ([]byte, error) {
			h := sha256.Sum256(b)
			return ecdsa.SignASN1(rand.Reader, ident.key, h[:])
		}
		s.ProcessNormalMsgReturns(0, nil)
		s.VerifyBlockSignatureStub = func(data []*protoutil.SignedData, _ *cb.ConfigEnvelope) error {
			seen := map[string]bool{}
			for _, d := range data {
				sid := &msppb.SerializedIdentity{}
				if proto.Unmarshal(d.Identity, sid) != nil || sid.Mspid != "TestMSP" {
					return errors.New("bad MSP")
				}
				cert, err := certificate(sid.IdBytes)
				if err != nil {
					return err
				}
				hash := sha256.Sum256(d.Data)
				if !ecdsa.VerifyASN1(cert.PublicKey.(*ecdsa.PublicKey), hash[:], d.Signature) {
					return errors.New("bad signature")
				}
				seen[string(cert.Raw)] = true
			}
			if len(seen) < 3 {
				return errors.New("insufficient block signers")
			}
			return nil
		}
		tc := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{ident.tls}, RootCAs: roots, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert}
		owner := &Consenter{secret: LocalSecret{ID: id, PrivateKey: keys[id], GlobalSecret: gs[id], GroupSecret: ls[id]}, chains: map[string]*Chain{}, client: &http.Client{Transport: &http.Transport{TLSClientConfig: tc.Clone()}, Timeout: time.Second}}
		path := filepath.Join(t.TempDir(), "journal.json")
		paths[id] = path
		chain, err := newChain(owner, s, m, path)
		if err != nil {
			t.Fatal(err)
		}
		owner.chains["tls-test"] = chain
		owner.server = &http.Server{Handler: http.HandlerFunc(owner.serve), ReadHeaderTimeout: time.Second}
		go owner.server.Serve(tls.NewListener(ident.listener, tc))
		supports[id] = s
		owners[id] = owner
		chains[id] = chain
		chain.viewTimeout = time.Second
	}
	defer func() {
		for _, c := range chains {
			c.Halt()
		}
		for _, o := range owners {
			o.server.Close()
			o.client.CloseIdleConnections()
		}
	}()
	for _, c := range chains {
		c.Start()
	}
	envelope := func(tx string) *cb.Envelope {
		return &cb.Envelope{Payload: protoutil.MarshalOrPanic(&cb.Payload{Header: &cb.Header{ChannelHeader: protoutil.MarshalOrPanic(&cb.ChannelHeader{Type: int32(cb.HeaderType_ENDORSER_TRANSACTION), ChannelId: "tls-test", TxId: tx})}, Data: []byte(tx)})}
	}
	wait := func(height uint64, exclude uint64) {
		t.Helper()
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			ok := true
			for id, s := range supports {
				if id != exclude && s.Height() < height {
					ok = false
				}
			}
			if ok {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		for id, s := range supports {
			t.Logf("node=%d height=%d state=%+v", id, s.Height(), chains[id].node.Snapshot())
		}
		t.Fatal("native TLS ordering timed out")
	}
	if err = chains[1].Order(envelope("first"), 0); err != nil {
		t.Fatal(err)
	}
	wait(2, 0)
	// A healthy primary must not be replaced merely because the channel was
	// idle longer than its round timeout before a new client request arrived.
	time.Sleep(1300 * time.Millisecond)
	if err = chains[1].Order(envelope("after-idle"), 0); err != nil {
		t.Fatal(err)
	}
	wait(3, 0)
	certificateMetadata := &cb.Metadata{}
	if err = proto.Unmarshal(supports[1].Block(2).Metadata.Metadata[cb.BlockMetadataIndex_ORDERER], certificateMetadata); err != nil {
		t.Fatal(err)
	}
	var certificate protocol.Certificate
	if err = json.Unmarshal(certificateMetadata.Value, &certificate); err != nil {
		t.Fatal(err)
	}
	if certificate.View != 0 {
		t.Fatalf("idle channel caused unnecessary view change: %d", certificate.View)
	}
	offline := chains[1].election().Primary
	chains[offline].Halt()
	ingress := uint64(1)
	if ingress == offline {
		ingress = 2
	}
	if err = chains[ingress].Order(envelope("while-primary-down"), 0); err != nil {
		t.Fatal(err)
	}
	wait(4, offline)
	restarted, err := newChain(owners[offline], supports[offline], m, paths[offline])
	if err != nil {
		t.Fatal(err)
	}
	owners[offline].mu.Lock()
	owners[offline].chains["tls-test"] = restarted
	owners[offline].mu.Unlock()
	chains[offline] = restarted
	restarted.viewTimeout = time.Second
	restarted.Start()
	if err = chains[3].Order(envelope("after-restart"), 0); err != nil {
		t.Fatal(err)
	}
	wait(5, 0)
	for _, s := range supports {
		a := s.Block(4)
		if !proto.Equal(a.Header, supports[1].Block(4).Header) {
			t.Fatal("different committed headers")
		}
	}
	chains[3].Halt()
	chains[4].Halt()
	baseline := supports[1].Height()
	if err = chains[1].Order(envelope("minority-must-not-commit"), 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if supports[1].Height() != baseline || supports[2].Height() != baseline {
		t.Fatal("minority committed a block")
	}
}
