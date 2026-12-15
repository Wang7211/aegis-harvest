// Offline trusted-dealer setup. Private shares never enter channel metadata.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	protocol "github.com/fabrictrace/mpbft"
)

type identity struct {
	ID             uint64 `json:"id"`
	Endpoint       string `json:"endpoint"`
	MSPID          string `json:"mspId"`
	Certificate    []byte `json:"certificate"`
	TLSCertificate []byte `json:"tlsCertificate"`
}
type metadata struct {
	Version  int             `json:"version"`
	Protocol protocol.Config `json:"protocol"`
	Nodes    []identity      `json:"nodes"`
}
type secret struct {
	ID           uint64 `json:"id"`
	PrivateKey   []byte `json:"privateKey"`
	GlobalSecret []byte `json:"globalSecret"`
	GroupSecret  []byte `json:"groupSecret"`
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func main() {
	count := flag.Int("nodes", 16, "ordering node count")
	groups := flag.Int("groups", 4, "group count; at least four nodes per group")
	channel := flag.String("channel", "mpbft-test", "channel ID")
	first := flag.Uint64("first-block", 1, "first block ordered by this consensus epoch")
	organizations := flag.String("orderers", "../network/organizations/ordererOrganizations/example.com/orderers", "existing Fabric orderer identity directory")
	out := flag.String("out", "../network/.mpbft/test", "new output directory (must not exist)")
	flag.Parse()
	if *count < 4 || *groups < 1 || *count%*groups != 0 || *count / *groups < 4 {
		must(fmt.Errorf("use equally sized groups of at least four nodes"))
	}
	m := metadata{Version: 1, Protocol: protocol.Config{Channel: *channel, Epoch: 1, FirstSequence: *first, Groups: *groups, GroupElectionInterval: 5, PrimaryElectionInterval: 10, Partitions: make([][]uint64, *groups)}}
	keys := map[uint64]ed25519.PrivateKey{}
	ids := []uint64{}
	for i := 1; i <= *count; i++ {
		id := uint64(i)
		name := "orderer.example.com"
		if i > 1 {
			name = fmt.Sprintf("orderer%d.example.com", i)
		}
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		must(err)
		keys[id] = priv
		ids = append(ids, id)
		m.Protocol.Members = append(m.Protocol.Members, protocol.Member{ID: id, Organization: "OrdererMSP", PublicKey: pub})
		m.Protocol.Partitions[(i-1)%*groups] = append(m.Protocol.Partitions[(i-1)%*groups], id)
		cert, err := os.ReadFile(filepath.Join(*organizations, name, "msp", "signcerts", name+"-cert.pem"))
		must(err)
		tls, err := os.ReadFile(filepath.Join(*organizations, name, "tls", "server.crt"))
		must(err)
		m.Nodes = append(m.Nodes, identity{ID: id, Endpoint: name + ":7080", MSPID: "OrdererMSP", Certificate: cert, TLSCertificate: tls})
	}
	q := m.Protocol.Required()
	pub, global, err := protocol.GenerateThreshold(ids, q, *channel+"/epoch1/global")
	must(err)
	m.Protocol.GlobalThreshold = &pub
	local := map[uint64][]byte{}
	for i, g := range m.Protocol.Partitions {
		q, err := protocol.Quorum(len(g), (len(g)-1)/3)
		must(err)
		pub, shares, err := protocol.GenerateThreshold(g, q, fmt.Sprintf("%s/epoch1/group%d", *channel, i))
		must(err)
		m.Protocol.GroupThresholds = append(m.Protocol.GroupThresholds, pub)
		for id, b := range shares {
			local[id] = b
		}
	}
	must(m.Protocol.ValidateCrypto())
	// mkdir, not MkdirAll: never silently replace an existing private-key set.
	must(os.Mkdir(*out, 0700))
	b, err := json.MarshalIndent(m, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(*out, "metadata.json"), b, 0644))
	for _, id := range ids {
		b, err := json.Marshal(secret{id, keys[id], global[id], local[id]})
		must(err)
		must(os.WriteFile(filepath.Join(*out, fmt.Sprintf("node%d.json", id)), b, 0600))
	}
	fmt.Printf("Created public metadata and %d private node shares; channel=%s global quorum=%d config=%s\n", *count, *channel, q, m.Protocol.Hash())
}
