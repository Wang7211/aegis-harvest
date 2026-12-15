package mpbft

// Research implementation of Shamir-threshold BLS over BLS12-381. Setup uses an
// explicit trusted offline dealer; this is not a distributed key generation claim.
import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	bls "github.com/kilic/bls12-381"
	"math/big"
	"sort"
)

var scalarOrder, _ = new(big.Int).SetString("73eda753299d7d483339d80809a1d80553bda402fffe5bfeffffffff00000001", 16)
var hashDomain = []byte("MPPBFT_BLS12381G1_XMD:SHA-256_SSWU_RO_V1_")

type ThresholdPublic struct {
	Context     string            `json:"context"`
	Threshold   int               `json:"threshold"`
	Members     []uint64          `json:"members"`
	PublicKey   []byte            `json:"publicKey"`
	Shares      map[uint64][]byte `json:"shares"`
	Commitments [][]byte          `json:"commitments"`
}
type PartialSignature struct {
	ID        uint64 `json:"id"`
	Signature []byte `json:"signature"`
}

func scalar(raw []byte) (*big.Int, error) {
	v := new(big.Int).SetBytes(raw)
	if len(raw) != 32 || v.Sign() <= 0 || v.Cmp(scalarOrder) >= 0 {
		return nil, errors.New("invalid secret scalar")
	}
	return v, nil
}
func GenerateThreshold(ids []uint64, threshold int, context string) (ThresholdPublic, map[uint64][]byte, error) {
	if context == "" || threshold < 1 || threshold > len(ids) || len(ids) > 1024 {
		return ThresholdPublic{}, nil, errors.New("invalid threshold setup")
	}
	ids = append([]uint64{}, ids...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for i, id := range ids {
		if id == 0 || (i > 0 && ids[i-1] == id) {
			return ThresholdPublic{}, nil, errors.New("invalid share IDs")
		}
	}
	g := bls.NewG2()
	coeff := make([]*big.Int, threshold)
	pub := ThresholdPublic{Context: context, Threshold: threshold, Members: ids, Shares: map[uint64][]byte{}}
	for i := range coeff {
		for {
			v, e := rand.Int(rand.Reader, scalarOrder)
			if e != nil {
				return pub, nil, e
			}
			if v.Sign() != 0 {
				coeff[i] = v
				break
			}
		}
		point := g.New()
		g.MulScalarBig(point, g.One(), coeff[i])
		pub.Commitments = append(pub.Commitments, g.ToCompressed(point))
	}
	pub.PublicKey = append([]byte{}, pub.Commitments[0]...)
	secrets := map[uint64][]byte{}
	for _, id := range ids {
		x := new(big.Int).SetUint64(id)
		v := new(big.Int)
		for i := len(coeff) - 1; i >= 0; i-- {
			v.Mul(v, x).Add(v, coeff[i]).Mod(v, scalarOrder)
		}
		if v.Sign() == 0 {
			return GenerateThreshold(ids, threshold, context)
		}
		secrets[id] = v.FillBytes(make([]byte, 32))
		point := g.New()
		g.MulScalarBig(point, g.One(), v)
		pub.Shares[id] = g.ToCompressed(point)
	}
	return pub, secrets, pub.Validate()
}
func (p ThresholdPublic) Validate() error {
	if p.Context == "" || p.Threshold < 1 || p.Threshold > len(p.Members) || len(p.Members) > 1024 || len(p.Commitments) != p.Threshold || len(p.Shares) != len(p.Members) {
		return errors.New("invalid threshold public configuration")
	}
	g := bls.NewG2()
	commitments := make([]*bls.PointG2, len(p.Commitments))
	for i, raw := range p.Commitments {
		point, e := g.FromCompressed(raw)
		if e != nil || g.IsZero(point) || !g.InCorrectSubgroup(point) {
			return errors.New("invalid polynomial commitment")
		}
		commitments[i] = point
	}
	if !bytes.Equal(p.PublicKey, p.Commitments[0]) {
		return errors.New("master public key differs from polynomial")
	}
	seen := map[uint64]bool{}
	for _, id := range p.Members {
		if id == 0 || seen[id] {
			return errors.New("duplicate threshold member")
		}
		seen[id] = true
		actual, e := g.FromCompressed(p.Shares[id])
		if e != nil || g.IsZero(actual) || !g.InCorrectSubgroup(actual) {
			return errors.New("invalid public share")
		}
		expected := g.New()
		x := new(big.Int).SetUint64(id)
		for i := len(commitments) - 1; i >= 0; i-- {
			g.MulScalarBig(expected, expected, x)
			g.Add(expected, expected, commitments[i])
		}
		if !bytes.Equal(g.ToCompressed(expected), p.Shares[id]) {
			return errors.New("public share is not bound to committed polynomial")
		}
	}
	return nil
}
func (p ThresholdPublic) message(message []byte) []byte {
	raw, _ := json.Marshal(struct {
		Context string `json:"context"`
		Message []byte `json:"message"`
	}{p.Context, message})
	return raw
}
func (p ThresholdPublic) Sign(id uint64, secret, message []byte) (PartialSignature, error) {
	v, e := scalar(secret)
	if e != nil {
		return PartialSignature{}, e
	}
	if len(p.Shares[id]) == 0 {
		return PartialSignature{}, errors.New("unknown threshold signer")
	}
	g2 := bls.NewG2()
	check := g2.New()
	g2.MulScalarBig(check, g2.One(), v)
	if !bytes.Equal(g2.ToCompressed(check), p.Shares[id]) {
		return PartialSignature{}, errors.New("secret share does not match configured identity")
	}
	g := bls.NewG1()
	h, e := g.HashToCurve(p.message(message), hashDomain)
	if e != nil {
		return PartialSignature{}, e
	}
	sig := g.New()
	g.MulScalarBig(sig, h, v)
	return PartialSignature{id, g.ToCompressed(sig)}, nil
}
func (p ThresholdPublic) VerifyPartial(partial PartialSignature, message []byte) error {
	key, ok := p.Shares[partial.ID]
	if !ok {
		return errors.New("unknown partial signer")
	}
	return p.verify(key, partial.Signature, message)
}
func (p ThresholdPublic) verify(key, signature, message []byte) error {
	g1, g2 := bls.NewG1(), bls.NewG2()
	sig, e := g1.FromCompressed(signature)
	if e != nil || g1.IsZero(sig) || !g1.InCorrectSubgroup(sig) {
		return errors.New("invalid BLS signature")
	}
	pk, e := g2.FromCompressed(key)
	if e != nil || g2.IsZero(pk) || !g2.InCorrectSubgroup(pk) {
		return errors.New("invalid BLS public key")
	}
	h, e := g1.HashToCurve(p.message(message), hashDomain)
	if e != nil {
		return e
	}
	if !bls.NewEngine().AddPair(sig, g2.One()).AddPairInv(h, pk).Check() {
		return errors.New("BLS pairing check failed")
	}
	return nil
}
func (p ThresholdPublic) Combine(partials []PartialSignature, message []byte) ([]byte, error) {
	if len(partials) < p.Threshold || len(partials) > len(p.Members) {
		return nil, errors.New("insufficient or excess threshold shares")
	}
	values := append([]PartialSignature{}, partials...)
	sort.Slice(values, func(i, j int) bool { return values[i].ID < values[j].ID })
	for i, v := range values {
		if i > 0 && values[i-1].ID == v.ID {
			return nil, errors.New("duplicate threshold signer")
		}
		if e := p.VerifyPartial(v, message); e != nil {
			return nil, e
		}
	}
	values = values[:p.Threshold]
	g := bls.NewG1()
	aggregate := g.New()
	for i, v := range values {
		xi := new(big.Int).SetUint64(v.ID)
		numerator, denominator := big.NewInt(1), big.NewInt(1)
		for j, w := range values {
			if i == j {
				continue
			}
			xj := new(big.Int).SetUint64(w.ID)
			numerator.Mul(numerator, new(big.Int).Neg(xj)).Mod(numerator, scalarOrder)
			denominator.Mul(denominator, new(big.Int).Sub(xi, xj)).Mod(denominator, scalarOrder)
		}
		inverse := new(big.Int).ModInverse(denominator, scalarOrder)
		if inverse == nil {
			return nil, errors.New("invalid interpolation denominator")
		}
		lambda := new(big.Int).Mul(numerator, inverse)
		lambda.Mod(lambda, scalarOrder)
		point, e := g.FromCompressed(v.Signature)
		if e != nil {
			return nil, e
		}
		term := g.New()
		g.MulScalarBig(term, point, lambda)
		g.Add(aggregate, aggregate, term)
	}
	signature := g.ToCompressed(aggregate)
	return signature, p.Verify(signature, message)
}
func (p ThresholdPublic) Verify(signature, message []byte) error {
	return p.verify(p.PublicKey, signature, message)
}
