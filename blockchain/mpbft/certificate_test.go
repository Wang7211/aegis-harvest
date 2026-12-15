package mpbft

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func keyedConfig(n, groups int) (Config, map[uint64]ed25519.PrivateKey) {
	c := testConfig(n, groups)
	keys := map[uint64]ed25519.PrivateKey{}
	for i := range c.Members {
		p, k, _ := ed25519.GenerateKey(rand.Reader)
		c.Members[i].PublicKey = p
		keys[c.Members[i].ID] = k
	}
	return c, keys
}
func TestCertificateSignaturesThresholdAndReplay(t *testing.T) {
	c, keys := keyedConfig(16, 4)
	votes := []Vote{}
	for i := uint64(1); i <= 11; i++ {
		v, e := NewVote(c, i, 7, 2, Commit, Digest([]byte("block")), keys[i])
		if e != nil {
			t.Fatal(e)
		}
		votes = append(votes, v)
	}
	cert, e := NewCertificate(c, votes)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = NewCertificate(c, votes[:10]); e == nil {
		t.Fatal("undersized certificate accepted")
	}
	duplicate := append([]Vote{}, votes...)
	duplicate[10] = duplicate[0]
	if _, e = NewCertificate(c, duplicate); e == nil {
		t.Fatal("duplicate signatures counted")
	}
	cert.Votes[0].Digest = Digest([]byte("tampered"))
	if VerifyCertificate(c, cert) == nil {
		t.Fatal("tampered value accepted")
	}
	vote := votes[1]
	other := c
	other.Channel = "other"
	if VerifyVote(other, vote) == nil {
		t.Fatal("cross-channel replay accepted")
	}
	other = c
	other.Epoch++
	if VerifyVote(other, vote) == nil {
		t.Fatal("cross-epoch replay accepted")
	}
	a, _ := NewVote(c, 1, 7, 2, Prepare, Digest([]byte("a")), keys[1])
	b, _ := NewVote(c, 1, 7, 2, Prepare, Digest([]byte("b")), keys[1])
	if (Equivocation{a, b}).Verify(c) != nil {
		t.Fatal("valid equivocation proof rejected")
	}
	b.View++
	if (Equivocation{a, b}).Verify(c) == nil {
		t.Fatal("unsigned accusation accepted")
	}
}
func TestGroupCertificateCannotReplaceGlobalQuorum(t *testing.T) {
	c, keys := keyedConfig(16, 4)
	e, _ := Elect(c, InitialScores(c), 0, 0, "genesis")
	votes := []Vote{}
	for _, id := range e.Groups[0][:3] {
		v, _ := NewVote(c, id, 0, 0, Commit, Digest([]byte("block")), keys[id])
		votes = append(votes, v)
	}
	if VerifyGroupBundle(c, e, GroupBundle{Group: 0, Votes: votes}, true) != nil {
		t.Fatal("valid local quorum rejected")
	}
	if _, err := NewCertificate(c, votes); err == nil {
		t.Fatal("local quorum authorized a global decision")
	}
	if VerifyGroupBundle(c, e, GroupBundle{Group: 1, Votes: votes}, true) == nil {
		t.Fatal("cross-group votes accepted")
	}
}
func TestDurableJournalReplacementAndCorruption(t *testing.T) {
	j := &FileJournal{Path: filepath.Join(t.TempDir(), "state.json")}
	empty, e := j.Load()
	if e != nil || len(empty) != 0 {
		t.Fatal(e)
	}
	for _, data := range []string{`{"view":1,"vote":"a"}`, `{"view":2,"vote":"a"}`, "{\n  \"view\": 3, \"vote\": \"a\"\n}"} {
		if e = j.Save([]byte(data)); e != nil {
			t.Fatal(e)
		}
		got, e := j.Load()
		if e != nil {
			t.Fatal(e)
		}
		var a, b any
		json.Unmarshal(got, &a)
		json.Unmarshal([]byte(data), &b)
		if !equalJSON(a, b) {
			t.Fatal("journal data changed")
		}
	}
	if e = os.WriteFile(j.Path, []byte(`{"version":1,"data":{},"digest":"bad"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = j.Load(); e == nil {
		t.Fatal("corrupt journal accepted")
	}
}
func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
