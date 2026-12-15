// Package secure implements the research client's hybrid encryption and an
// object-specific, blind update of Lewko-Waters MA-ABE ciphertext components.
// It never treats an application permission check as cryptographic decryption.
package secure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/fentec-project/bn256"
	"github.com/fentec-project/gofe/abe"
)

const Suite = "LW11-MAABE-AES256GCM-v1-research"

func B64(b []byte) string            { return base64.StdEncoding.EncodeToString(b) }
func Bytes(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }
func Digest(b []byte) string         { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

type Public struct {
	Attribute string `json:"attribute"`
	Alpha     string `json:"alpha"`
	Y         string `json:"y"`
}
type Key struct {
	GID       string `json:"gid"`
	Attribute string `json:"attribute"`
	Value     string `json:"value"`
}
type Component struct {
	C1 string `json:"c1"`
	C2 string `json:"c2"`
	C3 string `json:"c3"`
}
type Header struct {
	Suite      string               `json:"suite"`
	Policy     string               `json:"policy"`
	C0         string               `json:"c0"`
	Components map[string]Component `json:"components"`
	Sym        string               `json:"sym"`
	IV         string               `json:"iv"`
}
type Secret struct {
	Alpha string `json:"alpha"`
	Y     string `json:"y"`
}
type UpdateToken struct {
	Old      string `json:"old"`
	New      string `json:"new"`
	C2Digest string `json:"c2Digest"`
	Delta1   string `json:"delta1"`
	Delta3   string `json:"delta3"`
}
type Encrypted struct {
	Cipher string `json:"cipher"`
	Nonce  string `json:"nonce"`
	Header Header `json:"header"`
}

func NewSecret() (Secret, error) {
	a, e := rand.Int(rand.Reader, bn256.Order)
	if e != nil {
		return Secret{}, e
	}
	y, e := rand.Int(rand.Reader, bn256.Order)
	if e != nil {
		return Secret{}, e
	}
	return Secret{a.String(), y.String()}, nil
}
func scalar(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok || n.Sign() < 0 || n.Cmp(bn256.Order) >= 0 {
		return nil, errors.New("invalid scalar")
	}
	return n, nil
}
func g1(s string) (*bn256.G1, error) {
	b, e := Bytes(s)
	if e != nil {
		return nil, e
	}
	v := new(bn256.G1)
	_, e = v.Unmarshal(b)
	return v, e
}
func g2(s string) (*bn256.G2, error) {
	b, e := Bytes(s)
	if e != nil {
		return nil, e
	}
	v := new(bn256.G2)
	_, e = v.Unmarshal(b)
	return v, e
}
func gt(s string) (*bn256.GT, error) {
	b, e := Bytes(s)
	if e != nil {
		return nil, e
	}
	v := new(bn256.GT)
	_, e = v.Unmarshal(b)
	return v, e
}
func authority(attr string, s Secret) (*abe.MAABEAuth, error) {
	a, e := scalar(s.Alpha)
	if e != nil {
		return nil, e
	}
	y, e := scalar(s.Y)
	if e != nil {
		return nil, e
	}
	m := abe.NewMAABE()
	return &abe.MAABEAuth{ID: strings.Split(attr, ":")[0], Maabe: m, Sk: &abe.MAABESecKey{Attribs: []string{attr}, Alpha: map[string]*big.Int{attr: a}, Y: map[string]*big.Int{attr: y}}, Pk: &abe.MAABEPubKey{Attribs: []string{attr}, EggToAlpha: map[string]*bn256.GT{attr: new(bn256.GT).ScalarMult(m.Gt, a)}, GToY: map[string]*bn256.G2{attr: new(bn256.G2).ScalarMult(m.G2, y)}}}, nil
}
func PublicKey(attr string, s Secret) (Public, error) {
	a, e := authority(attr, s)
	if e != nil {
		return Public{}, e
	}
	return Public{attr, B64(a.Pk.EggToAlpha[attr].Marshal()), B64(a.Pk.GToY[attr].Marshal())}, nil
}
func Issue(gid, attr string, s Secret) (Key, error) {
	if gid == "" {
		return Key{}, errors.New("empty GID")
	}
	a, e := authority(attr, s)
	if e != nil {
		return Key{}, e
	}
	keys, e := a.GenerateAttribKeys(gid, []string{attr})
	if e != nil {
		return Key{}, e
	}
	return Key{gid, attr, B64(keys[0].Key.Marshal())}, nil
}

func Encode(c *abe.MAABECipher, policy string) Header {
	h := Header{Suite: Suite, Policy: policy, C0: B64(c.C0.Marshal()), Components: map[string]Component{}, Sym: B64(c.SymEnc), IV: B64(c.Iv)}
	for a, v := range c.C1x {
		h.Components[a] = Component{B64(v.Marshal()), B64(c.C2x[a].Marshal()), B64(c.C3x[a].Marshal())}
	}
	return h
}
func Decode(h Header) (*abe.MAABECipher, error) {
	if h.Suite != Suite || len(h.Policy) > 8192 || len(h.Components) == 0 || len(h.Components) > 64 {
		return nil, errors.New("invalid encapsulation")
	}
	m, e := abe.BooleanToMSP(h.Policy, false)
	if e != nil {
		return nil, e
	}
	c0, e := gt(h.C0)
	if e != nil {
		return nil, e
	}
	sym, e := Bytes(h.Sym)
	if e != nil || len(sym) == 0 || len(sym)%16 != 0 {
		return nil, errors.New("invalid wrapped key")
	}
	iv, e := Bytes(h.IV)
	if e != nil || len(iv) != 16 {
		return nil, errors.New("invalid IV")
	}
	c := &abe.MAABECipher{C0: c0, C1x: map[string]*bn256.GT{}, C2x: map[string]*bn256.G2{}, C3x: map[string]*bn256.G2{}, Msp: m, SymEnc: sym, Iv: iv}
	for _, a := range m.RowToAttrib {
		v, ok := h.Components[a]
		if !ok {
			return nil, errors.New("missing component")
		}
		c.C1x[a], e = gt(v.C1)
		if e != nil {
			return nil, e
		}
		c.C2x[a], e = g2(v.C2)
		if e != nil {
			return nil, e
		}
		c.C3x[a], e = g2(v.C3)
		if e != nil {
			return nil, e
		}
	}
	return c, nil
}
func Encrypt(plain, aad []byte, policy string, pubs []Public) (Encrypted, error) {
	if len(plain) == 0 || len(plain) > 32<<20 {
		return Encrypted{}, errors.New("file must be between 1 byte and 32 MiB")
	}
	if len(policy) > 8192 || len(pubs) > 64 {
		return Encrypted{}, errors.New("policy too large")
	}
	m, e := abe.BooleanToMSP(policy, false)
	if e != nil {
		return Encrypted{}, e
	}
	pks := []*abe.MAABEPubKey{}
	for _, p := range pubs {
		a, e := gt(p.Alpha)
		if e != nil {
			return Encrypted{}, e
		}
		y, e := g2(p.Y)
		if e != nil {
			return Encrypted{}, e
		}
		pks = append(pks, &abe.MAABEPubKey{Attribs: []string{p.Attribute}, EggToAlpha: map[string]*bn256.GT{p.Attribute: a}, GToY: map[string]*bn256.G2{p.Attribute: y}})
	}
	key := make([]byte, 32)
	if _, e = rand.Read(key); e != nil {
		return Encrypted{}, e
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return Encrypted{}, e
	}
	g, e := cipher.NewGCM(block)
	if e != nil {
		return Encrypted{}, e
	}
	nonce := make([]byte, g.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return Encrypted{}, e
	}
	c, e := abe.NewMAABE().Encrypt(B64(key), m, pks)
	if e != nil {
		return Encrypted{}, e
	}
	return Encrypted{B64(g.Seal(nil, nonce, plain, aad)), B64(nonce), Encode(c, policy)}, nil
}
func Decrypt(v Encrypted, aad []byte, keys []Key) (plain []byte, err error) {
	defer func() {
		if recover() != nil {
			plain = nil
			err = errors.New("invalid encapsulation or key")
		}
	}()
	c, e := Decode(v.Header)
	if e != nil {
		return nil, e
	}
	ks := []*abe.MAABEKey{}
	gid := ""
	seen := map[string]bool{}
	for _, k := range keys {
		if gid == "" {
			gid = k.GID
		}
		if gid != k.GID || seen[k.Attribute] {
			return nil, errors.New("keys must belong to one GID and distinct attributes")
		}
		seen[k.Attribute] = true
		v, e := g1(k.Value)
		if e != nil {
			return nil, e
		}
		ks = append(ks, &abe.MAABEKey{Gid: k.GID, Attrib: k.Attribute, Key: v})
	}
	if len(ks) == 0 {
		return nil, errors.New("no attribute keys")
	}
	secret, e := abe.NewMAABE().Decrypt(c, ks)
	if e != nil {
		return nil, errors.New("attributes or versions do not satisfy policy")
	}
	key, e := Bytes(secret)
	if e != nil || len(key) != 32 {
		return nil, errors.New("invalid session key")
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	g, e := cipher.NewGCM(block)
	if e != nil {
		return nil, e
	}
	nonce, e := Bytes(v.Nonce)
	if e != nil || len(nonce) != g.NonceSize() {
		return nil, errors.New("invalid nonce")
	}
	data, e := Bytes(v.Cipher)
	if e != nil {
		return nil, e
	}
	return g.Open(nil, nonce, data, aad)
}

// MakeUpdate runs only at an AA. The proxy receives object-bound group elements,
// never master-key scalars, a user key, a session key, or a data plaintext.
func MakeUpdate(oldAttr, newAttr string, oldSecret, newSecret Secret, c Component) (UpdateToken, error) {
	oa, e := scalar(oldSecret.Alpha)
	if e != nil {
		return UpdateToken{}, e
	}
	na, e := scalar(newSecret.Alpha)
	if e != nil {
		return UpdateToken{}, e
	}
	oy, e := scalar(oldSecret.Y)
	if e != nil {
		return UpdateToken{}, e
	}
	ny, e := scalar(newSecret.Y)
	if e != nil {
		return UpdateToken{}, e
	}
	c2, e := g2(c.C2)
	if e != nil {
		return UpdateToken{}, e
	}
	da := new(big.Int).Mod(new(big.Int).Sub(na, oa), bn256.Order)
	dy := new(big.Int).Mod(new(big.Int).Sub(ny, oy), bn256.Order)
	d1 := bn256.Pair(new(bn256.G1).ScalarBaseMult(da), c2)
	d3 := new(bn256.G2).ScalarMult(c2, dy)
	return UpdateToken{oldAttr, newAttr, Digest([]byte(c.C2)), B64(d1.Marshal()), B64(d3.Marshal())}, nil
}
func UpdateHeader(h Header, t UpdateToken) (Header, error) {
	c, ok := h.Components[t.Old]
	if !ok || Digest([]byte(c.C2)) != t.C2Digest {
		return Header{}, errors.New("update token belongs to another object or version")
	}
	if _, ok = h.Components[t.New]; ok {
		return Header{}, errors.New("version already exists")
	}
	c1, e := gt(c.C1)
	if e != nil {
		return Header{}, e
	}
	d1, e := gt(t.Delta1)
	if e != nil {
		return Header{}, e
	}
	c3, e := g2(c.C3)
	if e != nil {
		return Header{}, e
	}
	d3, e := g2(t.Delta3)
	if e != nil {
		return Header{}, e
	}
	copyBytes, _ := json.Marshal(h)
	var out Header
	json.Unmarshal(copyBytes, &out)
	delete(out.Components, t.Old)
	out.Components[t.New] = Component{B64(new(bn256.GT).Add(c1, d1).Marshal()), c.C2, B64(new(bn256.G2).Add(c3, d3).Marshal())}
	out.Policy = strings.ReplaceAll(out.Policy, t.Old, t.New)
	if _, e = Decode(out); e != nil {
		return Header{}, fmt.Errorf("updated header: %w", e)
	}
	return out, nil
}
