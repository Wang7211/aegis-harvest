package collaboration

import (
	"backend/pkg"
	"backend/secure"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type governanceInput struct{ ID, User, Reason, OperationID string }

func governanceAction(a string) bool {
	return a == "organization.suspend" || a == "organization.resume" || a == "organization.exit" || a == "organization.transfer" || a == "member.restore"
}
func identityRecord(m *Member, st *State) map[string]any {
	org, msp, kind, enabled := m.Org, 1, "applicant", active(st, m)
	if o := st.Organizations[m.Org]; o != nil {
		msp = o.MSP
		kind = o.Kind
	}
	if m.Admin {
		org = "platform"
		kind = "platform"
		enabled = true
	}
	return map[string]any{"id": m.ID, "org": org, "msp": fmt.Sprintf("Org%dMSP", msp), "kind": kind, "publicKey": m.PublicKey, "active": enabled, "memberStatus": m.Status}
}
func governanceChange(st *State, uid, action string, in governanceInput) (*Organization, error) {
	m := st.Members[uid]
	if m == nil {
		return nil, errors.New("reviewer required")
	}
	o := st.Organizations[in.ID]
	if action == "member.restore" {
		target := st.Members[in.User]
		if target == nil || target.Admin || !orgManager(st, m, target.Org) || target.Status != "disabled" {
			return nil, errors.New("manager and disabled enterprise member required")
		}
		o = st.Organizations[target.Org]
		if !organizationValid(o) {
			return nil, errors.New("approved enterprise required")
		}
		target.Status = "active"
		target.Revision++
		return o, nil
	}
	if o == nil || len(strings.TrimSpace(in.Reason)) < 3 {
		return nil, errors.New("enterprise and specific reason required")
	}
	switch action {
	case "organization.suspend":
		if !m.Admin || o.Status != "approved" {
			return nil, errors.New("platform reviewer and approved enterprise required")
		}
		o.Status = "suspended"
	case "organization.resume":
		if !m.Admin || o.Status != "suspended" {
			return nil, errors.New("platform reviewer and suspended enterprise required")
		}
		o.Status = "approved"
		if !organizationValid(o) {
			return nil, errors.New("renew valid credentials before resuming")
		}
	case "organization.exit":
		if !m.Admin || (o.Status != "approved" && o.Status != "suspended") {
			return nil, errors.New("platform reviewer and operating enterprise required")
		}
		o.Status = "exited"
	case "organization.transfer":
		target := st.Members[in.User]
		if (!m.Admin && !(active(st, m) && o.Owner == uid)) || target == nil || target.Org != o.ID || target.ID == o.Owner || target.Status != "active" || target.RecoveryID != "" || target.PublicKey == "" || o.Status == "exited" {
			return nil, errors.New("current owner or platform and another eligible enterprise member required")
		}
		if old := st.Members[o.Owner]; old != nil {
			old.Role = "member"
		}
		o.Owner = target.ID
		target.Role = "manager"
	default:
		return nil, errors.New("unknown governance operation")
	}
	o.ReviewNote = in.Reason
	return o, nil
}
func (s *Service) manageGovernance(ctx context.Context, uid, action string, input json.RawMessage) (any, error) {
	var in governanceInput
	if e := json.Unmarshal(input, &in); e != nil {
		return nil, e
	}
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	o, e := governanceChange(st, uid, action, in)
	if e != nil {
		return nil, e
	}
	in.OperationID = "govern_" + secure.Digest(body([]any{uid, action, in.ID, in.User, o.Revision}))[:48]
	if requestID := manageRequestID(ctx, uid, action); requestID != "" {
		in.OperationID = requestID
	}
	input = body(in)
	if _, e = s.Repo.DB.ExecContext(ctx, "INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,subject_org,input,state) VALUES(?,?,?,?,?,?,?,'pending')", in.OperationID, uid, action, in.User, "", o.ID, string(input)); e != nil {
		return nil, e
	}
	if manageRequestID(ctx, uid, action) != "" {
		out, _, e := s.resumeKnownManage(ctx, uid, action, input)
		return out, e
	}
	return s.executeGovernance(ctx, uid, action, input)
}
func (s *Service) executeGovernance(ctx context.Context, uid, action string, input json.RawMessage) (any, error) {
	var in governanceInput
	json.Unmarshal(input, &in)
	return s.runJob(ctx, in.OperationID, func(work context.Context) (any, error) {
		locked, release, e := s.operationLocks(work, uid, action, input)
		if e != nil {
			return nil, e
		}
		defer release()
		return s.applyGovernance(locked, uid, action, input)
	})
}
func (s *Service) applyGovernance(ctx context.Context, uid, action string, input json.RawMessage) (any, error) {
	var out any
	var in governanceInput
	json.Unmarshal(input, &in)
	e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		// A durable receipt makes retries after SQL projection failure deterministic.
		var receipt string
		e := s.Repo.DB.QueryRowContext(ctx, "SELECT state FROM workspace_jobs WHERE id=?", in.OperationID).Scan(&receipt)
		if e != nil {
			return e
		}
		if receipt == "done" {
			out = st.Organizations[in.ID]
			return nil
		}
		o, e := governanceChange(st, uid, action, in)
		if e != nil {
			return e
		}
		o.Revision++
		identities := []map[string]any{}
		ids := []string{}
		for _, m := range st.Members {
			if m.Org == o.ID && m.PublicKey != "" {
				ids = append(ids, m.ID)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			identities = append(identities, identityRecord(st.Members[id], st))
		}
		if _, e = s.Repo.DB.ExecContext(ctx, "UPDATE workspace_jobs SET external_started=TRUE WHERE id=?", in.OperationID); e != nil {
			return e
		}
		if _, e = pkg.WorkspaceInvoke(1, "ApplyWorkspaceGovernance", string(body(map[string]any{"operationId": in.OperationID, "organization": o, "identities": identities}))); e != nil {
			return e
		}
		if action == "organization.suspend" || action == "organization.exit" {
			for _, d := range st.Documents {
				affected := false
				for _, id := range ids {
					if d.Grants[id] {
						d.Grants[id] = false
						affected = true
					}
				}
				if affected && d.State == "anchored" {
					if e = s.rotateDocument(ctx, st, d, in.OperationID+":"+d.ID); e != nil {
						return e
					}
				}
			}
			for _, r := range st.Shares {
				if target := st.Members[r.User]; target != nil && target.Org == o.ID && (r.Status == "approved" || r.Status == "pending") {
					r.Status = "revoked"
				}
			}
		}
		if _, e = tx.Exec("UPDATE workspace_jobs SET state='done',last_error='' WHERE id=?", in.OperationID); e != nil {
			return e
		}
		out = o
		return audit(tx, uid, action, o.ID, map[string]any{"operationId": in.OperationID, "reason": in.Reason})
	})
	if e != nil {
		_, _ = s.Repo.DB.ExecContext(ctx, "UPDATE workspace_jobs SET last_error=? WHERE id=?", e.Error(), in.OperationID)
	}
	return out, e
}
func (s *Service) recoverManagement(ctx context.Context) {
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT actor,action,input FROM workspace_jobs WHERE state='pending' AND next_retry<=NOW() AND (lease_until IS NULL OR lease_until<NOW()) AND action IN ('organization.suspend','organization.resume','organization.exit','organization.transfer','member.restore') ORDER BY created_at,id LIMIT 10")
	if e != nil {
		return
	}
	type job struct {
		actor, action string
		input         []byte
	}
	jobs := []job{}
	for rows.Next() {
		var j job
		if rows.Scan(&j.actor, &j.action, &j.input) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		_, _ = s.executeGovernance(ctx, j.actor, j.action, j.input)
	}
}
