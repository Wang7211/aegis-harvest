package collaboration

import (
	"backend/secure"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Storage struct {
	APIs, Clusters []string
	Client         *http.Client
	Replicas       int
	ProxyURL       string
	ProxyToken     string
}

type StorageNode struct {
	Name        string `json:"name"`
	Online      bool   `json:"online"`
	PeerID      string `json:"peerId"`
	Connections int    `json:"connections"`
}
type StorageDiagnostics struct {
	Nodes            []StorageNode   `json:"nodes"`
	RequiredReplicas int             `json:"requiredReplicas"`
	ClusterPeers     json.RawMessage `json:"clusterPeers"`
}

func (s *Storage) Diagnostics(ctx context.Context) (*StorageDiagnostics, error) {
	if s.ProxyURL != "" {
		raw, e := s.proxy(ctx, "GET", "/storage/status", nil)
		if e != nil {
			return nil, e
		}
		var d StorageDiagnostics
		e = json.Unmarshal(raw, &d)
		return &d, e
	}
	out := &StorageDiagnostics{Nodes: make([]StorageNode, len(s.APIs)), RequiredReplicas: s.Replicas, ClusterPeers: json.RawMessage("[]")}
	var wait sync.WaitGroup
	for i, endpoint := range s.APIs {
		wait.Add(1)
		go func(index int, base string) {
			defer wait.Done()
			node := StorageNode{Name: fmt.Sprintf("storage%d", index)}
			defer func() { out.Nodes[index] = node }()
			child, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			fetch := func(path string, target any) error {
				req, e := http.NewRequestWithContext(child, "POST", base+path, nil)
				if e != nil {
					return e
				}
				r, e := s.Client.Do(req)
				if e != nil {
					return e
				}
				defer r.Body.Close()
				if r.StatusCode != 200 {
					return fmt.Errorf("node offline")
				}
				return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(target)
			}
			var identity struct{ ID string }
			if fetch("/api/v0/id", &identity) != nil {
				return
			}
			node.Online = true
			node.PeerID = identity.ID
			var peers struct{ Peers []struct{ Peer string } }
			if fetch("/api/v0/swarm/peers", &peers) == nil {
				unique := map[string]bool{}
				for _, p := range peers.Peers {
					unique[p.Peer] = true
				}
				node.Connections = len(unique)
			}
		}(i, endpoint)
	}
	wait.Wait()
	if raw, e := s.Peers(ctx); e == nil {
		objects := []json.RawMessage{}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		for {
			var object json.RawMessage
			if decoder.Decode(&object) != nil {
				break
			}
			objects = append(objects, object)
		}
		out.ClusterPeers = body(objects)
	}
	return out, nil
}

var cidPattern = regexp.MustCompile(`^[a-zA-Z0-9]{40,120}$`)

func (s *Storage) request(ctx context.Context, method, path string, data []byte, ctype string, cluster bool) ([]byte, error) {
	endpoints := s.APIs
	if cluster {
		endpoints = s.Clusters
	}
	var last error
	for _, base := range endpoints {
		req, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, bytes.NewReader(data))
		if e != nil {
			return nil, e
		}
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		res, e := s.Client.Do(req)
		if e != nil {
			last = e
			continue
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, 48<<20))
		res.Body.Close()
		if e == nil && res.StatusCode >= 200 && res.StatusCode < 300 {
			return b, nil
		}
		last = fmt.Errorf("storage HTTP %d: %.200s", res.StatusCode, b)
	}
	return nil, fmt.Errorf("all storage endpoints failed: %v", last)
}
func (s *Storage) Put(ctx context.Context, data []byte) (string, error) {
	if s.ProxyURL != "" {
		b, e := s.proxy(ctx, "POST", "/objects", data)
		if e != nil {
			return "", e
		}
		var v struct {
			CID string `json:"cid"`
		}
		e = json.Unmarshal(b, &v)
		if e != nil || !cidPattern.MatchString(v.CID) {
			return "", fmt.Errorf("invalid proxy CID")
		}
		return v.CID, nil
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	p, e := w.CreateFormFile("file", "object.bin")
	if e != nil {
		return "", e
	}
	p.Write(data)
	w.Close()
	raw, e := s.request(ctx, "POST", "/api/v0/add?pin=true&cid-version=1&raw-leaves=true", b.Bytes(), w.FormDataContentType(), false)
	if e != nil {
		return "", e
	}
	var obj struct{ Hash string }
	if e = json.Unmarshal(bytes.TrimSpace(raw), &obj); e != nil || !cidPattern.MatchString(obj.Hash) {
		return "", fmt.Errorf("invalid IPFS add response")
	}
	_, e = s.request(ctx, "POST", "/pins/"+obj.Hash+"?replication-min=2&replication-max=3", nil, "", true)
	if e != nil {
		return "", e
	}
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		n, e := s.ReplicaCount(ctx, obj.Hash)
		if e == nil && n >= s.Replicas {
			return obj.Hash, nil
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("replica confirmation timed out: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
func (s *Storage) ReplicaCount(ctx context.Context, cid string) (int, error) {
	if !cidPattern.MatchString(cid) {
		return 0, fmt.Errorf("invalid CID")
	}
	if s.ProxyURL != "" {
		b, e := s.proxy(ctx, "GET", "/pins/"+cid, nil)
		if e != nil {
			return 0, e
		}
		var v struct {
			Replicas int `json:"replicas"`
		}
		e = json.Unmarshal(b, &v)
		return v.Replicas, e
	}
	b, e := s.request(ctx, "GET", "/pins/"+cid, nil, "", true)
	if e != nil {
		return 0, e
	}
	var v struct {
		PeerMap map[string]struct {
			Status string `json:"status"`
		} `json:"peer_map"`
	}
	if e = json.Unmarshal(b, &v); e != nil {
		return 0, e
	}
	n := 0
	for _, p := range v.PeerMap {
		if p.Status == "pinned" {
			n++
		}
	}
	return n, nil
}
func (s *Storage) Get(ctx context.Context, cid string) ([]byte, error) {
	if !cidPattern.MatchString(cid) {
		return nil, fmt.Errorf("invalid CID")
	}
	if s.ProxyURL != "" {
		return s.proxy(ctx, "GET", "/objects/"+cid, nil)
	}
	return s.request(ctx, "POST", "/api/v0/cat?arg="+url.QueryEscape(cid), nil, "", false)
}
func (s *Storage) proxy(ctx context.Context, method, path string, data []byte) ([]byte, error) {
	r, e := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.ProxyURL, "/")+path, bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	r.Header.Set("Authorization", "Bearer "+s.ProxyToken)
	r.Header.Set("Content-Type", "application/octet-stream")
	response, e := s.Client.Do(r)
	if e != nil {
		return nil, e
	}
	defer response.Body.Close()
	b, e := io.ReadAll(io.LimitReader(response.Body, 48<<20))
	if e != nil {
		return nil, e
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("edge proxy HTTP %d: %.200s", response.StatusCode, b)
	}
	return b, nil
}
func (s *Storage) Peers(ctx context.Context) ([]byte, error) {
	if s.ProxyURL != "" {
		return s.proxy(ctx, "GET", "/cluster/peers", nil)
	}
	return s.request(ctx, "GET", "/peers", nil, "", true)
}
func (s *Storage) Aggregate(ctx context.Context, fields [][]string) (string, [][]ProofStep, error) {
	leaves := []string{}
	for _, f := range fields {
		leaves = append(leaves, Leaf(f))
	}
	expected, proofs := Merkle(leaves)
	if s.ProxyURL == "" {
		return expected, proofs, nil
	}
	b, e := s.proxy(ctx, "POST", "/merkle", body(fields))
	if e != nil {
		return "", nil, e
	}
	var out struct {
		Root   string        `json:"root"`
		Proofs [][]ProofStep `json:"proofs"`
	}
	if e = json.Unmarshal(b, &out); e != nil {
		return "", nil, e
	}
	if out.Root != expected || len(out.Proofs) != len(fields) {
		return "", nil, fmt.Errorf("untrusted proxy returned an inconsistent Merkle tree")
	}
	for i, f := range fields {
		if !VerifyLeaf(f, out.Proofs[i], out.Root) {
			return "", nil, fmt.Errorf("invalid proxy membership proof")
		}
	}
	return out.Root, out.Proofs, nil
}
func (s *Storage) Update(ctx context.Context, h secure.Header, t secure.UpdateToken) (secure.Header, error) {
	expected, e := secure.UpdateHeader(h, t)
	if e != nil {
		return secure.Header{}, e
	}
	if s.ProxyURL == "" {
		return expected, nil
	}
	b, e := s.proxy(ctx, "POST", "/update-header", body(map[string]any{"header": h, "token": t}))
	if e != nil {
		return secure.Header{}, e
	}
	var result secure.Header
	if e = json.Unmarshal(b, &result); e != nil {
		return result, e
	}
	if !bytes.Equal(body(expected), body(result)) {
		return secure.Header{}, fmt.Errorf("untrusted proxy returned an incorrect encapsulation update")
	}
	return result, nil
}

type ProofStep struct {
	Hash string `json:"hash"`
	Left bool   `json:"left"`
}

func Leaf(fields []string) string {
	b, _ := json.Marshal(fields)
	return secure.Digest(append([]byte("leaf:"), b...))
}
func Merkle(leaves []string) (string, [][]ProofStep) {
	if len(leaves) == 0 {
		return "", nil
	}
	paths := make([][]ProofStep, len(leaves))
	level := append([]string{}, leaves...)
	positions := make([]int, len(leaves))
	for i := range positions {
		positions[i] = i
	}
	for len(level) > 1 {
		for i, p := range positions {
			sib := p ^ 1
			if sib >= len(level) {
				sib = p
			}
			paths[i] = append(paths[i], ProofStep{level[sib], sib < p})
			positions[i] = p / 2
		}
		next := []string{}
		for i := 0; i < len(level); i += 2 {
			j := i + 1
			if j >= len(level) {
				j = i
			}
			next = append(next, secure.Digest([]byte("node:"+level[i]+level[j])))
		}
		level = next
	}
	return level[0], paths
}
func VerifyLeaf(fields []string, p []ProofStep, root string) bool {
	v := Leaf(fields)
	for _, s := range p {
		if s.Left {
			v = secure.Digest([]byte("node:" + s.Hash + v))
		} else {
			v = secure.Digest([]byte("node:" + v + s.Hash))
		}
	}
	return v == root
}
