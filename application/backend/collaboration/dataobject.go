package collaboration

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
)

const dataObjectMagic = "FTDATA1\n"

type DataMetadata struct {
	Suite          string `json:"suite"`
	OID            string `json:"oid"`
	Nonce          string `json:"nonce"`
	AAD            string `json:"aad"`
	OwnerSignature string `json:"ownerSignature"`
}

// Required non-secret decryption metadata lives with the ciphertext in IPFS.
func packData(m DataMetadata, cipher []byte) ([]byte, error) {
	meta, e := json.Marshal(m)
	if e != nil {
		return nil, e
	}
	if len(meta) > 8192 {
		return nil, errors.New("data metadata too large")
	}
	out := make([]byte, len(dataObjectMagic)+4+len(meta)+len(cipher))
	copy(out, []byte(dataObjectMagic))
	binary.BigEndian.PutUint32(out[len(dataObjectMagic):], uint32(len(meta)))
	copy(out[len(dataObjectMagic)+4:], meta)
	copy(out[len(dataObjectMagic)+4+len(meta):], cipher)
	return out, nil
}
func unpackData(b []byte) (DataMetadata, []byte, error) {
	var m DataMetadata
	start := len(dataObjectMagic) + 4
	if len(b) < start || !bytes.Equal(b[:len(dataObjectMagic)], []byte(dataObjectMagic)) {
		return m, nil, errors.New("invalid ciphertext object format")
	}
	n := int(binary.BigEndian.Uint32(b[len(dataObjectMagic):start]))
	if n < 1 || n > 8192 || start+n > len(b) {
		return m, nil, errors.New("invalid ciphertext metadata length")
	}
	if e := json.Unmarshal(b[start:start+n], &m); e != nil {
		return m, nil, e
	}
	if m.Suite != "AES256GCM-v1" {
		return m, nil, errors.New("unsupported data cipher suite")
	}
	return m, b[start+n:], nil
}
