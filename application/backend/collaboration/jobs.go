package collaboration

import (
	"backend/secure"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

type operationKey struct{}
type requestKey struct{}
type interactiveKey struct{}

var errJobBusy = errors.New("operation already running; inspect task status")

func operationID(ctx context.Context, prefix string) string {
	if v, ok := ctx.Value(operationKey{}).(string); ok {
		return prefix + secure.Digest([]byte(v))[:36]
	}
	return id(prefix)
}
func (s *Service) initJobs() error {
	columns := []struct{ name, ddl string }{
		{"external_started", "ADD external_started BOOLEAN NOT NULL DEFAULT FALSE"},
		{"attempts", "ADD attempts INT NOT NULL DEFAULT 0"}, {"next_retry", "ADD next_retry TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"}, {"lease_owner", "ADD lease_owner VARCHAR(100) NOT NULL DEFAULT ''"}, {"lease_until", "ADD lease_until TIMESTAMP NULL"}, {"result", "ADD result JSON NULL"}, {"updated_at", "ADD updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"}}
	for _, c := range columns {
		var n int
		if e := s.Repo.DB.QueryRow("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='workspace_jobs' AND column_name=?", c.name).Scan(&n); e != nil {
			return e
		}
		if n == 0 {
			if _, e := s.Repo.DB.Exec("ALTER TABLE workspace_jobs " + c.ddl); e != nil {
				return e
			}
		}
	}
	return nil
}
func (s *Service) runJob(ctx context.Context, id string, fn func(context.Context) (any, error)) (any, error) {
	// MySQL session lock and renewable lease cover both multiple goroutines and app replicas.
	conn, e := s.Repo.DB.Conn(ctx)
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	var ok int
	name := "job:" + secure.Digest([]byte(id))[:60]
	wait := 0
	if v, _ := ctx.Value(interactiveKey{}).(bool); v {
		wait = 30
	}
	if e = conn.QueryRowContext(ctx, "SELECT GET_LOCK(?,?)", name, wait).Scan(&ok); e != nil || ok != 1 {
		return nil, errJobBusy
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "DO RELEASE_LOCK(?)", name) }()
	var state string
	var previous []byte
	var attempts int
	var ready bool
	if e = s.Repo.DB.QueryRowContext(ctx, "SELECT state,result,attempts,next_retry<=NOW() FROM workspace_jobs WHERE id=?", id).Scan(&state, &previous, &attempts, &ready); e != nil {
		return nil, e
	}
	if state == "done" {
		var out any
		if len(previous) > 0 {
			json.Unmarshal(previous, &out)
		}
		return out, nil
	}
	if state == "failed" {
		return nil, errors.New("operation failed validation; review task before retry")
	}
	if !ready {
		return nil, errors.New("task scheduled for retry; inspect task status")
	}
	owner := operationID(context.Background(), "worker_")
	if _, e = s.Repo.DB.ExecContext(ctx, "UPDATE workspace_jobs SET attempts=attempts+1,lease_owner=?,lease_until=DATE_ADD(NOW(),INTERVAL 20 SECOND) WHERE id=?", owner, id); e != nil {
		return nil, e
	}
	work, cancel := context.WithCancel(context.WithValue(ctx, operationKey{}, id))
	defer cancel()
	heartbeatDone := make(chan struct{})
	defer close(heartbeatDone)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatDone:
				return
			case <-work.Done():
				return
			case <-ticker.C:
				_, _ = s.Repo.DB.ExecContext(work, "UPDATE workspace_jobs SET lease_until=DATE_ADD(NOW(),INTERVAL 20 SECOND) WHERE id=? AND lease_owner=?", id, owner)
			}
		}
	}()
	out, e := fn(work)
	if e == nil {
		_, e = s.Repo.DB.ExecContext(ctx, "UPDATE workspace_jobs SET state='done',result=?,last_error='',lease_owner='',lease_until=NULL WHERE id=?", string(body(out)), id)
		return out, e
	}
	delay := 5 << min(attempts, 6)
	state = "pending"
	if permanentJobError(e) {
		state = "failed"
	}
	_, _ = s.Repo.DB.ExecContext(context.Background(), "UPDATE workspace_jobs SET state=?,last_error=?,next_retry=DATE_ADD(NOW(),INTERVAL ? SECOND),lease_owner='',lease_until=NULL WHERE id=?", state, e.Error(), delay, id)
	return nil, e
}
func permanentJobError(e error) bool {
	v := e.Error()
	var transport net.Error
	if errors.As(e, &transport) || errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
		return false
	}
	if terminalAllocationError(v) {
		return true
	}
	for _, terminal := range []string{"separate sale action retired", "batch has changed", "current role or batch state", "enterprise credential is not currently valid", "signer no longer eligible", "affected by upstream recall", "insufficient available quantity", "input quantity", "opening allocation already"} {
		if strings.Contains(v, terminal) {
			return true
		}
	}
	for _, p := range []string{"Error ", "rpc error", "connection", "connect", "timeout", "deadline", "unavailable", "MVCC", "concurrent workspace", "operation collision", "GetState", "context canceled", "storage HTTP", "authority: HTTP", "synchronization pending", "scheduled for retry", "operation already running", "EOF", "broken pipe"} {
		if strings.Contains(v, p) {
			return false
		}
	}
	return true
}
func (s *Service) durableManage(ctx context.Context, uid, action string, input json.RawMessage) (any, error) {
	key, _ := ctx.Value(requestKey{}).(string)
	if key == "" {
		key = id("request_")
	}
	jobID := "manage_" + secure.Digest(body([]string{uid, action, key}))[:48]
	subject := ""
	if action == "organization.approve" || action == "organization.renew" || action == "member.approve" || action == "member.reject" {
		var in struct{ ID, User string }
		json.Unmarshal(input, &in)
		subject = in.ID
		if in.User != "" {
			st, e := s.Repo.Read(ctx)
			if e != nil {
				return nil, e
			}
			if target := st.Members[in.User]; target != nil {
				subject = target.Org
			}
		}
	}
	if _, e := s.Repo.DB.ExecContext(ctx, "INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,subject_org,input,state) VALUES(?,?,?,'','',?,?,'pending')", jobID, uid, "manage:"+action, subject, string(input)); e != nil {
		return nil, e
	}
	var saved []byte
	if e := s.Repo.DB.QueryRowContext(ctx, "SELECT input FROM workspace_jobs WHERE id=?", jobID).Scan(&saved); e != nil {
		return nil, e
	}
	var a, b any
	json.Unmarshal(saved, &a)
	json.Unmarshal(input, &b)
	if string(body(a)) != string(body(b)) {
		return nil, errors.New("idempotency key reused with different input")
	}
	return s.runJob(ctx, jobID, func(work context.Context) (any, error) { return s.manage(work, uid, action, input) })
}
func (s *Service) recoverGeneric(ctx context.Context) {
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT id,actor,action,input FROM workspace_jobs WHERE state='pending' AND next_retry<=NOW() AND (lease_until IS NULL OR lease_until<NOW()) AND (action LIKE 'manage:%' OR action='identity.enroll') ORDER BY created_at,id LIMIT 20")
	if e != nil {
		return
	}
	type job struct {
		id, actor, action string
		input             []byte
	}
	jobs := []job{}
	for rows.Next() {
		var j job
		if rows.Scan(&j.id, &j.actor, &j.action, &j.input) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		_, _ = s.runJob(ctx, j.id, func(work context.Context) (any, error) {
			if j.action == "identity.enroll" {
				var in struct {
					PublicKey string
					Wallet    json.RawMessage
				}
				json.Unmarshal(j.input, &in)
				locked, release, e := s.operationLocks(work, j.actor, j.action, j.input)
				if e != nil {
					return nil, e
				}
				defer release()
				return nil, s.enroll(locked, j.actor, in.PublicKey, in.Wallet)
			}
			return s.manage(work, j.actor, strings.TrimPrefix(j.action, "manage:"), j.input)
		})
	}
}
func (s *Service) jobs(ctx context.Context, uid string, page, size int) (any, error) {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	m := st.Members[uid]
	if m == nil {
		return nil, errors.New("member required")
	}
	where := "actor=?"
	args := []any{uid}
	if m.Admin {
		where = "1=1"
		args = nil
	}
	var total int
	if e = s.Repo.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM workspace_jobs WHERE "+where, args...).Scan(&total); e != nil {
		return nil, e
	}
	args = append(args, size, (page-1)*size)
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT id,actor,action,state,attempts,last_error,next_retry,COALESCE(lease_owner,''),created_at FROM workspace_jobs WHERE "+where+" ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?", args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, actor, action, state, next, lease, created string
		var last sql.NullString
		var attempts int
		if e = rows.Scan(&id, &actor, &action, &state, &attempts, &last, &next, &lease, &created); e != nil {
			return nil, e
		}
		out = append(out, map[string]any{"id": id, "actor": actor, "action": action, "state": state, "attempts": attempts, "error": last.String, "nextRetry": next, "running": lease != "", "created": created})
	}
	return map[string]any{"items": out, "total": total, "page": page, "size": size}, rows.Err()
}
func (s *Service) retryJob(ctx context.Context, uid, id string) error {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return e
	}
	m := st.Members[uid]
	var actor, state string
	if e = s.Repo.DB.QueryRowContext(ctx, "SELECT actor,state FROM workspace_jobs WHERE id=?", id).Scan(&actor, &state); e != nil {
		return e
	}
	if m == nil || !m.Admin && actor != uid {
		return errors.New("task owner or platform required")
	}
	if state == "done" {
		return fmt.Errorf("completed operation cannot be replayed")
	}
	_, e = s.Repo.DB.ExecContext(ctx, "UPDATE workspace_jobs SET state='pending',next_retry=NOW(),last_error='' WHERE id=? AND (lease_until IS NULL OR lease_until<NOW())", id)
	return e
}

func (s *Service) markRegistryExternal(ctx context.Context) error {
	if op, ok := ctx.Value(operationKey{}).(string); ok {
		_, e := s.Repo.DB.ExecContext(ctx, "UPDATE workspace_jobs SET external_started=TRUE WHERE id=?", op)
		return e
	}
	return nil
}
