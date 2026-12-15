// SPDX-License-Identifier: Apache-2.0
// Native MP-PBFT ordering integration for the Fabric Trace research system.
package mpbftconfig

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net"
	"sort"

	protocol "github.com/fabrictrace/mpbft"
	"github.com/golang/protobuf/proto"
	cb "github.com/hyperledger/fabric-protos-go/common"
	msppb "github.com/hyperledger/fabric-protos-go/msp"
	"github.com/hyperledger/fabric/protoutil"
)

type Identity struct {
	ID             uint64 `json:"id"`
	Endpoint       string `json:"endpoint"`
	MSPID          string `json:"mspId"`
	Certificate    []byte `json:"certificate"`
	TLSCertificate []byte `json:"tlsCertificate"`
}
type Metadata struct {
	Version  int             `json:"version"`
	Protocol protocol.Config `json:"protocol"`
	Nodes    []Identity      `json:"nodes"`
}

func Certificate(b []byte) (*x509.Certificate, error) {
	p, _ := pem.Decode(b)
	if p == nil {
		return nil, errors.New("certificate must be PEM")
	}
	return x509.ParseCertificate(p.Bytes)
}
func Decode(raw []byte) (Metadata, error) {
	var m Metadata
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, err
	}
	if m.Version != 1 {
		return m, errors.New("unsupported MP-PBFT metadata version")
	}
	if len(m.Protocol.Members) > 16 {
		return m, errors.New("native v1 profile supports at most 16 orderers within its wire-proof bound")
	}
	if err := m.Protocol.ValidateCrypto(); err != nil {
		return m, err
	}
	if len(m.Nodes) != len(m.Protocol.Members) {
		return m, errors.New("identity roster size mismatch")
	}
	seen := map[uint64]bool{}
	certs := map[string]bool{}
	endpoints := map[string]bool{}
	for _, n := range m.Nodes {
		if _, ok := m.Protocol.Member(n.ID); !ok || seen[n.ID] || n.MSPID == "" {
			return m, errors.New("invalid identity roster")
		}
		if _, _, err := net.SplitHostPort(n.Endpoint); err != nil {
			return m, err
		}
		cert, err := Certificate(n.Certificate)
		if err != nil {
			return m, err
		}
		if _, ok := cert.PublicKey.(*ecdsa.PublicKey); !ok {
			return m, errors.New("this adapter requires ECDSA Fabric signing identities")
		}
		tlsCert, err := Certificate(n.TLSCertificate)
		if err != nil {
			return m, err
		}
		if certs[string(cert.Raw)] || certs[string(tlsCert.Raw)] || endpoints[n.Endpoint] {
			return m, errors.New("duplicate node certificate/endpoint")
		}
		seen[n.ID] = true
		certs[string(cert.Raw)] = true
		certs[string(tlsCert.Raw)] = true
		endpoints[n.Endpoint] = true
	}
	return m, nil
}

// ValidateMetadata checks public channel metadata without reading node secrets.
func ValidateMetadata(raw []byte) error { _, err := Decode(raw); return err }

// BlockValidationPolicy requires q distinct configured node identities at peers.
func BlockValidationPolicy(m Metadata) *cb.Policy {
	nodes := append([]Identity{}, m.Nodes...)
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	principals := make([]*msppb.MSPPrincipal, 0, len(nodes))
	rules := make([]*cb.SignaturePolicy, 0, len(nodes))
	for i, n := range nodes {
		principals = append(principals, &msppb.MSPPrincipal{PrincipalClassification: msppb.MSPPrincipal_IDENTITY, Principal: protoutil.MarshalOrPanic(&msppb.SerializedIdentity{Mspid: n.MSPID, IdBytes: n.Certificate})})
		rules = append(rules, &cb.SignaturePolicy{Type: &cb.SignaturePolicy_SignedBy{SignedBy: int32(i)}})
	}
	env := &cb.SignaturePolicyEnvelope{Version: 0, Identities: principals, Rule: &cb.SignaturePolicy{Type: &cb.SignaturePolicy_NOutOf_{NOutOf: &cb.SignaturePolicy_NOutOf{N: int32(m.Protocol.Required()), Rules: rules}}}}
	return &cb.Policy{Type: int32(cb.Policy_SIGNATURE), Value: protoutil.MarshalOrPanic(env)}
}
func (m Metadata) IdentityFor(id uint64) (Identity, bool) {
	for _, n := range m.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Identity{}, false
}
func (m Metadata) VerifyFabric(v protocol.Vote, value, header []byte) error {
	if len(v.FabricSignature) > 4096 {
		return errors.New("oversized Fabric signature")
	}
	n, ok := m.IdentityFor(v.Sender)
	if !ok {
		return errors.New("unknown Fabric signer")
	}
	sig := &cb.MetadataSignature{}
	if err := proto.Unmarshal(v.FabricSignature, sig); err != nil {
		return err
	}
	sh := &cb.SignatureHeader{}
	if err := proto.Unmarshal(sig.SignatureHeader, sh); err != nil {
		return err
	}
	sid := &msppb.SerializedIdentity{}
	if err := proto.Unmarshal(sh.Creator, sid); err != nil {
		return err
	}
	cert, err := Certificate(sid.IdBytes)
	if err != nil {
		return err
	}
	expected, err := Certificate(n.Certificate)
	if err != nil {
		return err
	}
	// Fabric MSP canonicalizes an ECDSA certificate's CA signature to low-S.
	// That can change DER while retaining the exact signed identity (TBS).
	// Pin all identity fields, including key, issuer, serial, role and validity.
	if sid.Mspid != n.MSPID || !bytes.Equal(cert.RawTBSCertificate, expected.RawTBSCertificate) {
		return errors.New("Fabric identity does not match consensus signer")
	}
	input := append(append(append([]byte{}, value...), sig.SignatureHeader...), header...)
	digest := sha256.Sum256(input)
	if !ecdsa.VerifyASN1(cert.PublicKey.(*ecdsa.PublicKey), digest[:], sig.Signature) {
		return errors.New("invalid Fabric block signature")
	}
	return nil
}
