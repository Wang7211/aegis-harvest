package collaboration

import (
	"backend/secure"
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

type revocationContextKey struct{}
type revocationAuthorization struct{ Actor, Action, Target, Document string }

func authorizedRevocation(ctx context.Context, actor, action, target, doc string) bool {
	v, ok := ctx.Value(revocationContextKey{}).(revocationAuthorization)
	return ok && v.Actor == actor && v.Action == action && v.Target == target && v.Document == doc
}

func (s *Service) revocationPending(ctx context.Context, uid, doc string) bool {
	var n int
	e := s.Repo.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM workspace_jobs WHERE state<>'done' AND action IN ('share.revoke','member.disable','identity.recover.request','share.expire','organization.suspend','organization.exit') AND (target_user=? OR subject_org IN (SELECT JSON_UNQUOTE(JSON_EXTRACT(payload,'$.org')) FROM workspace_records WHERE kind='member' AND id=?)) AND (document_id='' OR document_id=?)", uid, uid, doc).Scan(&n)
	return e != nil || n > 0
}
func (s *Service) Manage(ctx context.Context, uid, action string, input json.RawMessage) (any, error) {
	if governanceAction(action) || action == "share.revoke" || action == "member.disable" {
		if out, found, e := s.resumeKnownManage(ctx, uid, action, input); found {
			return out, e
		}
	}
	if governanceAction(action) {
		return s.manageGovernance(ctx, uid, action, input)
	}
	if action != "share.revoke" && action != "member.disable" {
		return s.durableManage(ctx, uid, action, input)
	}
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	var in struct{ ID, User string }
	if e = json.Unmarshal(input, &in); e != nil {
		return nil, e
	}
	m := st.Members[uid]
	if m == nil || (!m.Admin && !active(st, m)) {
		return nil, errors.New("approved enterprise member required")
	}
	target, doc := "", ""
	if action == "share.revoke" {
		r := st.Shares[in.ID]
		if r == nil || r.Status != "approved" {
			return nil, errors.New("approved sharing grant required")
		}
		d := st.Documents[r.DocumentID]
		if d == nil || (d.Owner != uid && !orgManager(st, m, d.Org)) {
			return nil, errors.New("document manager required")
		}
		target = r.User
		doc = d.ID
	} else {
		v := st.Members[in.User]
		if v == nil || !orgManager(st, m, v.Org) || v.ID == uid || v.Admin {
			return nil, errors.New("cannot disable this member")
		}
		target = v.ID
	}
	revision := ""
	if v := st.Members[target]; v != nil {
		revision = fmt.Sprint(v.Revision)
	}
	jobID := "revoke_" + secure.Digest(body([]string{uid, action, target, doc, in.ID, revision}))
	if requestID := manageRequestID(ctx, uid, action); requestID != "" {
		jobID = requestID
	}
	_, e = s.Repo.DB.ExecContext(ctx, "INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,?,?,?,?,?,'pending')", jobID, uid, action, target, doc, string(input))
	if e != nil {
		return nil, e
	}
	jobContext := context.WithValue(ctx, revocationContextKey{}, revocationAuthorization{uid, action, target, doc})
	if manageRequestID(ctx, uid, action) != "" {
		out, _, e := s.resumeKnownManage(ctx, uid, action, input)
		return out, e
	}
	out, e := s.runJob(jobContext, jobID, func(work context.Context) (any, error) { return s.manage(work, uid, action, input) })
	return out, e
}
func (s *Service) recoverRevocations(ctx context.Context) {
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT id,actor,action,input,target_user,document_id FROM workspace_jobs WHERE state='pending' AND next_retry<=NOW() AND (lease_until IS NULL OR lease_until<NOW()) AND action IN ('share.revoke','member.disable') ORDER BY created_at,id LIMIT 10")
	if e != nil {
		return
	}
	type job struct {
		id, actor, action, target, doc string
		input                          []byte
	}
	jobs := []job{}
	for rows.Next() {
		var j job
		if rows.Scan(&j.id, &j.actor, &j.action, &j.input, &j.target, &j.doc) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		jobContext := context.WithValue(ctx, revocationContextKey{}, revocationAuthorization{j.actor, j.action, j.target, j.doc})
		_, _ = s.runJob(jobContext, j.id, func(work context.Context) (any, error) { return s.manage(work, j.actor, j.action, j.input) })
	}
}
func ValidateStage(b *Batch, kind, org, action string) error {
	if b == nil || b.Participants[kind] != org {
		return errors.New("this task belongs to another enterprise")
	}
	switch action {
	case "inspect.pass", "inspect.fail", "inspect.repass", "inspect.refail":
		isReview := action == "inspect.repass" || action == "inspect.refail"
		if kind == "quality" && ((b.Status == "pending_inspection" && !isReview) || (b.Status == "inspection_failed" && isReview)) {
			return nil
		}
	case "process":
		if kind == "factory" && b.Status == "inspection_passed" {
			return nil
		}
	case "dispatch":
		if kind == "logistics" && b.Status == "processed" {
			return nil
		}
	case "receive":
		if kind == "shop" && b.Status == "in_transit" {
			return nil
		}
	case "freeze":
		if kind != "shop" && b.Status != "frozen" && b.Status != "recalled" {
			return nil
		}
	case "release":
		if kind == "quality" && b.Status == "frozen" {
			return nil
		}
	case "recall":
		if kind == "quality" || kind == "farmer" || kind == "factory" {
			return nil
		}
	}
	return errors.New("current role or batch state does not permit this operation")
}
