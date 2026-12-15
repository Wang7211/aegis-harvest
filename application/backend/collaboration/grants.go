package collaboration

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

func grantExpiry(r *Share) time.Time {
	at, _ := time.Parse(time.RFC3339, r.ExpiresAt)
	if r.ExpiresAt == "" {
		at, _ = time.Parse(time.RFC3339, r.Created)
		at = at.Add(7 * 24 * time.Hour)
	}
	return at
}
func grantLive(r *Share) bool {
	return (r.Status == "approved" || r.Status == "pending") && time.Now().Before(grantExpiry(r))
}
func accessScope(st *State, d *Document, uid string) string {
	if d == nil {
		return ""
	}
	if d.Owner == uid {
		return "read"
	}
	if !d.Grants[uid] {
		return ""
	}
	scope := ""
	for _, r := range st.Shares {
		if r.DocumentID == d.ID && r.User == uid && r.Status == "approved" && grantLive(r) {
			if r.Scope == "read" || r.Scope == "" {
				return "read"
			}
			scope = "verify"
		}
	}
	return scope
}
func accessExpiry(st *State, d *Document, uid string) time.Time {
	limit := time.Now().Add(2 * time.Minute)
	if d.Owner == uid {
		return limit
	}
	var latest time.Time
	for _, r := range st.Shares {
		if r.DocumentID == d.ID && r.User == uid && r.Status == "approved" && grantLive(r) && (r.Scope == "" || r.Scope == "read") {
			at := grantExpiry(r)
			if at.After(latest) {
				latest = at
			}
		}
	}
	if latest.Before(limit) {
		return latest
	}
	return limit
}
func (s *Service) expireShares(ctx context.Context) {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return
	}
	for _, r := range st.Shares {
		if (r.Status != "pending" && r.Status != "approved") || grantLive(r) {
			continue
		}
		jobID := "expiry_" + r.ID
		if _, e = s.Repo.DB.ExecContext(ctx, "INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,?,'share.expire',?,?,?,'pending')", jobID, r.User, r.User, r.DocumentID, string(body(map[string]string{"id": r.ID}))); e == nil {
			_ = s.expireShare(ctx, r.ID)
		}
	}
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT input FROM workspace_jobs WHERE state='pending' AND next_retry<=NOW() AND (lease_until IS NULL OR lease_until<NOW()) AND action='share.expire' LIMIT 10")
	if e != nil {
		return
	}
	ids := []string{}
	for rows.Next() {
		var b []byte
		var in struct{ ID string }
		if rows.Scan(&b) == nil && json.Unmarshal(b, &in) == nil {
			ids = append(ids, in.ID)
		}
	}
	rows.Close()
	for _, id := range ids {
		_ = s.expireShare(ctx, id)
	}
}
func (s *Service) expireShare(ctx context.Context, id string) error {
	_, e := s.runJob(ctx, "expiry_"+id, func(work context.Context) (any, error) {
		locked, release, e := s.operationLocks(work, "", "share.expire", body(map[string]string{"id": id}))
		if e != nil {
			return nil, e
		}
		defer release()
		return nil, s.applyExpiry(locked, id)
	})
	return e
}
func (s *Service) applyExpiry(ctx context.Context, id string) error {
	return s.Repo.With(ctx, func(st *State, tx *Unit) error {
		r := st.Shares[id]
		if r == nil {
			return errors.New("share missing")
		}
		if r.Status == "approved" {
			r.Status = "expired"
			d := st.Documents[r.DocumentID]
			if d != nil {
				d.Grants[r.User] = false
				for _, other := range st.Shares {
					if other.DocumentID == d.ID && other.User == r.User && other.Status == "approved" && grantLive(other) {
						d.Grants[r.User] = true
					}
				}
				if e := s.rotateDocument(ctx, st, d, "share-expire:"+r.ID); e != nil {
					return e
				}
			}
		} else if r.Status == "pending" {
			r.Status = "expired"
		}
		_, e := tx.Exec("UPDATE workspace_jobs SET state='done',last_error='' WHERE id=?", "expiry_"+r.ID)
		return e
	})
}
