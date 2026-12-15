package collaboration

import (
	"backend/pkg"
	"backend/secure"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
)

func verifyNewKey(public, message, signature string) bool {
	key, e := secure.Bytes(public)
	sig, err := secure.Bytes(signature)
	return e == nil && err == nil && len(key) == ed25519.PublicKeySize && ed25519.Verify(key, []byte(message), sig)
}

type Recovery struct {
	ID               string          `json:"id"`
	User             string          `json:"user"`
	PublicKey        string          `json:"publicKey"`
	WalletDigest     string          `json:"walletDigest"`
	Wallet           json.RawMessage `json:"wallet,omitempty"`
	NewSignature     string          `json:"newSignature"`
	Reason           string          `json:"reason"`
	Status           string          `json:"status"`
	ManagerApproved  bool            `json:"managerApproved"`
	PlatformApproved bool            `json:"platformApproved"`
	Expires          string          `json:"expires"`
	Created          string          `json:"created"`
}

func (s *Service) RequestRecovery(ctx context.Context, uid string, input json.RawMessage) (any, error) {
	var r Recovery
	if e := json.Unmarshal(input, &r); e != nil {
		return nil, e
	}
	r.User = uid
	if r.ID == "" {
		r.ID = id("recovery_")
	}
	r.Status = "pending"
	r.Created = now()
	digest, e := secure.WalletDigest(r.Wallet)
	if e != nil {
		return nil, e
	}
	r.WalletDigest = digest
	var saved []byte
	if s.Repo.DB.QueryRowContext(ctx, "SELECT input FROM workspace_jobs WHERE id=?", "recovery_"+r.ID).Scan(&saved) == nil {
		var old Recovery
		json.Unmarshal(saved, &old)
		if old.User != uid || old.PublicKey != r.PublicKey || old.WalletDigest != r.WalletDigest {
			return nil, errors.New("recovery request id collision")
		}
	}
	pre, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	m := pre.Members[uid]
	if m == nil || m.Status != "active" || !organizationValid(pre.Organizations[m.Org]) || m.Admin || len(r.Reason) < 3 || !verifyNewKey(r.PublicKey, "RECOVER|"+r.ID+"|"+uid+"|"+r.PublicKey+"|"+r.WalletDigest, r.NewSignature) {
		return nil, errors.New("eligible enterprise identity and new-key proof required")
	}
	if len(saved) == 0 {
		raw, e := pkg.WorkspaceQuery("GetWorkspaceIdentity", uid)
		if e != nil {
			return nil, e
		}
		var identity secure.SigningIdentity
		if e = json.Unmarshal([]byte(raw), &identity); e != nil {
			return nil, e
		}
		if identity.PublicKey == r.PublicKey {
			return nil, errors.New("replacement signing key must be new")
		}
		for _, key := range identity.PreviousKeys {
			if key.PublicKey == r.PublicKey {
				return nil, errors.New("retired signing key cannot be reused")
			}
		}
	}
	if _, e = s.Repo.DB.ExecContext(ctx, "INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,?,'identity.recover.request',?,'',?,'pending')", "recovery_"+r.ID, uid, uid, string(body(r))); e != nil {
		return nil, e
	}
	return s.runJob(ctx, "recovery_"+r.ID, func(work context.Context) (any, error) {
		locked, release, e := s.operationLocks(work, uid, "identity.recover.request", input)
		if e != nil {
			return nil, e
		}
		defer release()
		return s.applyRecoveryRequest(locked, uid, r)
	})
}
func (s *Service) applyRecoveryRequest(ctx context.Context, uid string, r Recovery) (any, error) {
	var out any
	e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		m := st.Members[uid]
		if m == nil || m.Status != "active" || !organizationValid(st.Organizations[m.Org]) || m.PublicKey == "" || m.Admin || len(r.Reason) < 3 {
			return errors.New("企业有效身份、原签名身份与恢复原因必填；平台根身份使用离线备份恢复")
		}
		if !verifyNewKey(r.PublicKey, "RECOVER|"+r.ID+"|"+uid+"|"+r.PublicKey+"|"+r.WalletDigest, r.NewSignature) {
			return errors.New("new-key proof required")
		}
		if _, e := pkg.WorkspaceInvoke(1, "RequestWorkspaceRecovery", string(body(&r))); e != nil {
			return e
		}
		raw, e := pkg.WorkspaceQuery("GetWorkspaceRecovery", r.ID)
		if e != nil {
			return e
		}
		if e = json.Unmarshal([]byte(raw), &r); e != nil {
			return e
		}
		current, e := pkg.WorkspaceQuery("GetWorkspaceIdentity", uid)
		if e != nil {
			return e
		}
		var identity struct{ RecoveryID, PublicKey string }
		if e = json.Unmarshal([]byte(current), &identity); e != nil {
			return e
		}
		if identity.RecoveryID != r.ID {
			if r.Status == "approved" && identity.PublicKey == r.PublicKey {
				st.Recoveries[r.ID] = &r
				if e = s.projectRecovery(st, r.ID); e != nil {
					return e
				}
			} else {
				r.Status = "superseded"
				st.Recoveries[r.ID] = &r
			}
			out = &r
			_, e = tx.Exec("UPDATE workspace_jobs SET state='done' WHERE id=?", "recovery_"+r.ID)
			return e
		}
		st.Recoveries[r.ID] = &r
		m.RecoveryID = r.ID
		for _, d := range st.Documents {
			if d.Grants[uid] && d.State == "anchored" {
				if e = s.rotateDocument(ctx, st, d, "identity-recover:"+r.ID+":"+d.ID); e != nil {
					return e
				}
			}
		}
		if _, e = tx.Exec("UPDATE workspace_jobs SET state='done',last_error='' WHERE id=?", "recovery_"+r.ID); e != nil {
			return e
		}
		out = &r
		return audit(tx, uid, "identity.recover.request", uid, map[string]any{"requestId": r.ID, "newKeyDigest": secure.Digest([]byte(r.PublicKey))})
	})
	return out, e
}
func (s *Service) projectRecovery(st *State, id string) error {
	r := st.Recoveries[id]
	if r == nil {
		return errors.New("recovery request missing")
	}
	raw, e := pkg.WorkspaceQuery("GetWorkspaceRecovery", id)
	if e != nil {
		return e
	}
	if e = json.Unmarshal([]byte(raw), r); e != nil {
		return e
	}
	if r.Status == "approved" {
		target := st.Members[r.User]
		if target == nil {
			return errors.New("recovery target missing")
		}
		target.PublicKey = r.PublicKey
		target.Wallet = r.Wallet
		target.RecoveryID = ""
	}
	return nil
}

func visibleRecoveries(st *State, m *Member) []*Recovery {
	out := []*Recovery{}
	for _, r := range st.Recoveries {
		target := st.Members[r.User]
		if m.Admin || r.User == m.ID || target != nil && orgManager(st, m, target.Org) {
			copy := *r
			copy.Wallet = nil
			out = append(out, &copy)
		}
	}
	return out
}
func (s *Service) recoverIdentities(ctx context.Context) {
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT actor,input FROM workspace_jobs WHERE state='pending' AND next_retry<=NOW() AND (lease_until IS NULL OR lease_until<NOW()) AND action='identity.recover.request' LIMIT 10")
	if e != nil {
		return
	}
	type job struct {
		actor string
		input []byte
	}
	jobs := []job{}
	for rows.Next() {
		var j job
		if rows.Scan(&j.actor, &j.input) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		_, _ = s.RequestRecovery(ctx, j.actor, j.input)
	}
}
