// Each authority runs as a separate process with its own master-key volume.
package main

import (
	"backend/secure"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type state struct {
	Versions  map[string]int               `json:"versions"`
	Secrets   map[string]secure.Secret     `json:"secrets"`
	Rotations map[string]map[string]string `json:"rotations"`
}
type server struct {
	mu                  sync.Mutex
	s                   state
	domain, path, token string
}

func (s *server) save() error {
	b, e := json.Marshal(s.s)
	if e != nil {
		return e
	}
	if e = os.WriteFile(s.path+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(s.path+".tmp", s.path)
}
func attr(base string, v int) string { return base + ":v" + fmtInt(v) }
func fmtInt(v int) string            { b, _ := json.Marshal(v); return string(b) }
func (s *server) ensure(base string) (string, error) {
	if !strings.HasPrefix(base, s.domain+":") || len(base) > 200 || strings.ContainsAny(base, " ()\n") {
		return "", errors.New("invalid authority namespace")
	}
	if s.s.Versions[base] == 0 {
		v, e := secure.NewSecret()
		if e != nil {
			return "", e
		}
		s.s.Versions[base] = 1
		s.s.Secrets[attr(base, 1)] = v
		if e = s.save(); e != nil {
			return "", e
		}
	}
	return attr(base, s.s.Versions[base]), nil
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	allowed := os.Getenv("BROWSER_ORIGINS")
	for _, v := range strings.Split(allowed, ",") {
		if origin == v && v != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
	}
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "POST,GET,OPTIONS")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/health" {
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "authority": s.domain})
		return
	}
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var input struct {
		Attributes []string         `json:"attributes"`
		Base       string           `json:"base"`
		Operation  string           `json:"operation"`
		Old        string           `json:"old"`
		New        string           `json:"new"`
		Component  secure.Component `json:"component"`
		Claims     string           `json:"claims"`
		Signature  string           `json:"signature"`
	}
	if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); e != nil {
		http.Error(w, "invalid body", 400)
		return
	}
	fail := func(e error) { http.Error(w, e.Error(), 400) }
	if r.URL.Path == "/issue" {
		b, e := secure.Bytes(input.Claims)
		if e != nil {
			fail(e)
			return
		}
		mac := hmac.New(sha256.New, []byte(s.token))
		mac.Write(b)
		sig, e := hex.DecodeString(input.Signature)
		if e != nil || !hmac.Equal(sig, mac.Sum(nil)) {
			http.Error(w, "invalid issuance ticket", 403)
			return
		}
		var claims struct {
			GID        string   `json:"gid"`
			Attributes []string `json:"attributes"`
			Expires    int64    `json:"expires"`
		}
		if e = json.Unmarshal(b, &claims); e != nil || claims.Expires <= time.Now().Unix() || claims.Expires > time.Now().Add(5*time.Minute).Unix() || len(claims.Attributes) > 64 {
			http.Error(w, "expired ticket", 403)
			return
		}
		keys := []secure.Key{}
		for _, a := range claims.Attributes {
			v, ok := s.s.Secrets[a]
			cut := strings.LastIndex(a, ":v")
			if !ok || cut < 0 || !strings.HasPrefix(a, s.domain+":") || attr(a[:cut], s.s.Versions[a[:cut]]) != a {
				http.Error(w, "attribute version is no longer current", 409)
				return
			}
			k, e := secure.Issue(claims.GID, a, v)
			if e != nil {
				fail(e)
				return
			}
			keys = append(keys, k)
		}
		json.NewEncoder(w).Encode(map[string]any{"keys": keys})
		return
	}
	if !hmac.Equal([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) {
		http.Error(w, "authority control credential required", 403)
		return
	}
	switch r.URL.Path {
	case "/public":
		pubs := []secure.Public{}
		for _, base := range input.Attributes {
			a, e := s.ensure(base)
			if e != nil {
				fail(e)
				return
			}
			p, e := secure.PublicKey(a, s.s.Secrets[a])
			if e != nil {
				fail(e)
				return
			}
			pubs = append(pubs, p)
		}
		json.NewEncoder(w).Encode(map[string]any{"public": pubs})
	case "/rotate":
		if input.Operation == "" {
			fail(errors.New("operation ID required"))
			return
		}
		if v, ok := s.s.Rotations[input.Operation]; ok {
			json.NewEncoder(w).Encode(v)
			return
		}
		old, e := s.ensure(input.Base)
		if e != nil {
			fail(e)
			return
		}
		secret, e := secure.NewSecret()
		if e != nil {
			fail(e)
			return
		}
		s.s.Versions[input.Base]++
		next := attr(input.Base, s.s.Versions[input.Base])
		s.s.Secrets[next] = secret
		v := map[string]string{"old": old, "new": next, "created": time.Now().UTC().Format(time.RFC3339)}
		s.s.Rotations[input.Operation] = v
		if e = s.save(); e != nil {
			fail(e)
			return
		}
		json.NewEncoder(w).Encode(v)
	case "/token":
		old, ok := s.s.Secrets[input.Old]
		next, ok2 := s.s.Secrets[input.New]
		if !ok || !ok2 || !strings.HasPrefix(input.Old, s.domain+":") || strings.Split(input.Old, ":v")[0] != strings.Split(input.New, ":v")[0] {
			fail(errors.New("unknown update versions"))
			return
		}
		v, e := secure.MakeUpdate(input.Old, input.New, old, next, input.Component)
		if e != nil {
			fail(e)
			return
		}
		json.NewEncoder(w).Encode(v)
	default:
		http.NotFound(w, r)
	}
}
func main() {
	domain := os.Getenv("AUTHORITY_DOMAIN")
	token := os.Getenv("AUTHORITY_TOKEN")
	if domain == "" || len(token) < 32 {
		log.Fatal("authority domain and a 32-byte control token required")
	}
	dir := os.Getenv("AUTHORITY_DATA")
	if dir == "" {
		dir = "/data"
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		log.Fatal(e)
	}
	s := &server{domain: domain, path: filepath.Join(dir, "master-keys.json"), token: token, s: state{map[string]int{}, map[string]secure.Secret{}, map[string]map[string]string{}}}
	b, e := os.ReadFile(s.path)
	if e == nil {
		if e = json.Unmarshal(b, &s.s); e != nil {
			log.Fatal(e)
		}
	} else if !os.IsNotExist(e) {
		log.Fatal(e)
	}
	log.Printf("%s attribute authority listening on :9500", domain)
	log.Fatal(http.ListenAndServe(":9500", s))
}
