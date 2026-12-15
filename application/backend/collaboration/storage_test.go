package collaboration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMerkleProofsDetectTampering(t *testing.T) {
	fields := [][]string{{"report1", "batch1", "inspection_report"}, {"report2", "batch1", "temperature_csv"}, {"report3", "batch2", "inspection_report"}}
	leaves := []string{}
	for _, f := range fields {
		leaves = append(leaves, Leaf(f))
	}
	root, proofs := Merkle(leaves)
	for i, f := range fields {
		if !VerifyLeaf(f, proofs[i], root) {
			t.Fatal("valid proof rejected")
		}
		bad := append([]string{}, f...)
		bad[1] = "different-batch"
		if VerifyLeaf(bad, proofs[i], root) {
			t.Fatal("cross-batch substitution accepted")
		}
	}
	proofs[0][0].Hash = leaves[0]
	if VerifyLeaf(fields[0], proofs[0], root) {
		t.Fatal("bad sibling accepted")
	}
}

func TestUntrustedProxyCannotReplaceMerkleRoot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"root":"forged","proofs":[[]]}`)) }))
	defer server.Close()
	s := Storage{ProxyURL: server.URL, Client: server.Client()}
	if _, _, err := s.Aggregate(context.Background(), [][]string{{"report", "batch"}}); err == nil {
		t.Fatal("forged proxy root accepted")
	}
}

func TestAnchorPayloadDoesNotGrowWithDocumentList(t *testing.T) {
	a := Anchor{ID: "a", Root: "r", ManifestCID: "cid", VersionDigest: "v", Owner: "org", Epoch: 1, Count: 1, Documents: []string{"secret-document-id"}}
	first, _ := json.Marshal(anchorPublic(&a))
	for i := 0; i < 100; i++ {
		a.Documents = append(a.Documents, "another-secret-document-id")
	}
	second, _ := json.Marshal(anchorPublic(&a))
	if string(first) != string(second) {
		t.Fatal("object indexes leaked into transaction payload")
	}
}
