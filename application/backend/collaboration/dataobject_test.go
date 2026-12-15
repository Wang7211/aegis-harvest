package collaboration

import (
	"bytes"
	"testing"
)

func TestCiphertextObjectRetainsDecryptionMetadata(t *testing.T) {
	m := DataMetadata{"AES256GCM-v1", "object1", "nonce", "aad", "signature"}
	data := bytes.Repeat([]byte{0, 1, 2, 255}, 150000)
	encoded, e := packData(m, data)
	if e != nil {
		t.Fatal(e)
	}
	meta, cipher, e := unpackData(encoded)
	if e != nil || meta != m || !bytes.Equal(data, cipher) {
		t.Fatal("IPFS object cannot be recovered independently of database metadata", e)
	}
	if len(encoded)-len(data) > 1024 {
		t.Fatal("unexpected storage expansion")
	}
	encoded[8] = 255
	if _, _, e = unpackData(encoded); e == nil {
		t.Fatal("invalid metadata length accepted")
	}
}
