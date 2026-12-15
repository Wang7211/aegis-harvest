// The untrusted edge worker has storage credentials only. No DB, authentication
// secret, Fabric identity, attribute master key, or user key is mounted here.
package main

import (
	"backend/collaboration"
	"backend/secure"
	"context"
	"crypto/hmac"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func main() {
	token := os.Getenv("EDGE_PROXY_TOKEN")
	if len(token) < 32 {
		log.Fatal("edge proxy credential required")
	}
	storage := &collaboration.Storage{APIs: strings.Split(os.Getenv("IPFS_APIS"), ","), Clusters: strings.Split(os.Getenv("IPFS_CLUSTER_APIS"), ","), Client: &http.Client{Timeout: 15 * time.Second}, Replicas: 2}
	go connectPrivatePeers(storage)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.Write([]byte(`{"ok":true}`))
			return
		}
		if !hmac.Equal([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) {
			http.Error(w, "proxy credential required", 403)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
		defer cancel()
		r.Body = http.MaxBytesReader(w, r.Body, 48<<20)
		var out any
		var e error
		switch {
		case r.Method == "GET" && r.URL.Path == "/storage/status":
			out, e = storage.Diagnostics(ctx)
		case r.Method == "POST" && r.URL.Path == "/objects":
			var b []byte
			b, e = io.ReadAll(r.Body)
			if e == nil {
				var cid string
				cid, e = storage.Put(ctx, b)
				out = map[string]string{"cid": cid}
			}
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/objects/"):
			var b []byte
			b, e = storage.Get(ctx, strings.TrimPrefix(r.URL.Path, "/objects/"))
			if e == nil {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Write(b)
				return
			}
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/pins/"):
			var n int
			n, e = storage.ReplicaCount(ctx, strings.TrimPrefix(r.URL.Path, "/pins/"))
			out = map[string]int{"replicas": n}
		case r.Method == "GET" && r.URL.Path == "/cluster/peers":
			var b []byte
			b, e = storage.Peers(ctx)
			if e == nil {
				w.Header().Set("Content-Type", "application/json")
				w.Write(b)
				return
			}
		case r.Method == "POST" && r.URL.Path == "/merkle":
			var fields [][]string
			e = json.NewDecoder(r.Body).Decode(&fields)
			if e == nil && (len(fields) == 0 || len(fields) > 100) {
				http.Error(w, "between 1 and 100 leaves required", 400)
				return
			}
			if e == nil {
				var root string
				var proofs [][]collaboration.ProofStep
				root, proofs, e = storage.Aggregate(ctx, fields)
				out = map[string]any{"root": root, "proofs": proofs}
			}
		case r.Method == "POST" && r.URL.Path == "/update-header":
			var in struct {
				Header secure.Header      `json:"header"`
				Token  secure.UpdateToken `json:"token"`
			}
			e = json.NewDecoder(r.Body).Decode(&in)
			if e == nil {
				out, e = secure.UpdateHeader(in.Header, in.Token)
			}
		default:
			http.NotFound(w, r)
			return
		}
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	log.Print("ciphertext-only edge worker listening on :9600")
	server := &http.Server{Addr: ":9600", Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 180 * time.Second, WriteTimeout: 180 * time.Second, IdleTimeout: 60 * time.Second}
	log.Fatal(server.ListenAndServe())
}

// Docker multicast discovery is not reliable on every host. Persist explicit
// private bootstrap addresses and reconnect after a node or network restart.
func connectPrivatePeers(s *collaboration.Storage) {
	for {
		for _, target := range s.APIs {
			u, err := url.Parse(target)
			if err != nil || u.Hostname() == "" {
				continue
			}
			response, err := s.Client.Post(target+"/api/v0/id", "", nil)
			if err != nil {
				continue
			}
			var identity struct{ ID string }
			err = json.NewDecoder(response.Body).Decode(&identity)
			response.Body.Close()
			if err != nil || identity.ID == "" {
				continue
			}
			address := "/dns4/" + u.Hostname() + "/tcp/4001/p2p/" + identity.ID
			for _, source := range s.APIs {
				if source == target {
					continue
				}
				for _, action := range []string{"bootstrap/add", "swarm/connect"} {
					r, err := s.Client.Post(source+"/api/v0/"+action+"?arg="+url.QueryEscape(address), "", nil)
					if err == nil {
						io.Copy(io.Discard, r.Body)
						r.Body.Close()
					}
				}
			}
		}
		time.Sleep(30 * time.Second)
	}
}
