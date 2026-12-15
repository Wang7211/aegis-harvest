package mpbft

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	protocol "github.com/fabrictrace/mpbft"
	cb "github.com/hyperledger/fabric-protos-go/common"
	msppb "github.com/hyperledger/fabric-protos-go/msp"
	"github.com/hyperledger/fabric/protoutil"
	"math/big"
	"testing"
	"time"
)

func TestFabricIdentityAcceptsCanonicalECDSACertificate(t *testing.T) {
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "identity-test-ca"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(der)
	key, original := issue(t, ca, caKey, 2)
	cert, _ := certificate(original)
	// ECDSA (r,s) and (r,n-s) are valid signatures over identical TBS bytes.
	// Fabric's MSP converts the CA signature to low-S before serializing identity.
	var outer struct {
		TBS       asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}
	if _, err = asn1.Unmarshal(cert.Raw, &outer); err != nil {
		t.Fatal(err)
	}
	var pair struct{ R, S *big.Int }
	if _, err = asn1.Unmarshal(cert.Signature, &pair); err != nil {
		t.Fatal(err)
	}
	pair.S = new(big.Int).Sub(caKey.Curve.Params().N, pair.S)
	sig, _ := asn1.Marshal(pair)
	outer.Signature = asn1.BitString{Bytes: sig, BitLength: len(sig) * 8}
	changed, err := asn1.Marshal(outer)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := x509.ParseCertificate(changed)
	if err != nil {
		t.Fatal(err)
	}
	if err = canonical.CheckSignatureFrom(ca); err != nil {
		t.Fatal(err)
	}
	actual := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: changed})
	m := Metadata{Nodes: []Identity{{ID: 1, MSPID: "TestMSP", Certificate: original}}}
	makeVote := func(signer *ecdsa.PrivateKey, identity []byte) protocol.Vote {
		sh := protoutil.MarshalOrPanic(&cb.SignatureHeader{Creator: protoutil.MarshalOrPanic(&msppb.SerializedIdentity{Mspid: "TestMSP", IdBytes: identity}), Nonce: []byte("test-nonce")})
		data := append(append(append([]byte{}, []byte("metadata")...), sh...), []byte("header")...)
		hash := sha256.Sum256(data)
		signature, err := ecdsa.SignASN1(rand.Reader, signer, hash[:])
		if err != nil {
			t.Fatal(err)
		}
		return protocol.Vote{Sender: 1, FabricSignature: protoutil.MarshalOrPanic(&cb.MetadataSignature{SignatureHeader: sh, Signature: signature})}
	}
	vote := makeVote(key, actual)
	if err = m.VerifyFabric(vote, []byte("metadata"), []byte("header")); err != nil {
		t.Fatal(err)
	}
	otherKey, otherCert := issue(t, ca, caKey, 3)
	if err = m.VerifyFabric(makeVote(otherKey, otherCert), []byte("metadata"), []byte("header")); err == nil {
		t.Fatal("different certified identity accepted as the pinned node")
	}
	if err = m.VerifyFabric(vote, []byte("metadata"), []byte("different-header")); err == nil {
		t.Fatal("wrong block accepted")
	}
}
