package collaboration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type Repository struct{ DB *sql.DB }

func (r *Repository) Init() error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS workspace_records (kind VARCHAR(24) NOT NULL,id VARCHAR(100) NOT NULL,payload JSON NOT NULL,updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,PRIMARY KEY(kind,id))`,
		`CREATE TABLE IF NOT EXISTS workspace_jobs (id VARCHAR(100) PRIMARY KEY,actor VARCHAR(100) NOT NULL,action VARCHAR(80) NOT NULL,target_user VARCHAR(100) NOT NULL,document_id VARCHAR(100) NOT NULL,input JSON NOT NULL,state VARCHAR(20) NOT NULL,last_error TEXT,created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,INDEX target_idx(target_user,state))`,
		`CREATE TABLE IF NOT EXISTS workspace_audit (id BIGINT AUTO_INCREMENT PRIMARY KEY,actor VARCHAR(100) NOT NULL,action VARCHAR(80) NOT NULL,object_id VARCHAR(100) NOT NULL,detail JSON NOT NULL,created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,INDEX actor_idx(actor),INDEX object_idx(object_id))`,
	} {
		if _, e := r.DB.Exec(q); e != nil {
			return e
		}
	}
	var n int
	if e := r.DB.QueryRow("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='workspace_jobs' AND column_name='subject_org'").Scan(&n); e != nil {
		return e
	}
	if n == 0 {
		if _, e := r.DB.Exec("ALTER TABLE workspace_jobs ADD subject_org VARCHAR(100) NOT NULL DEFAULT '', ADD INDEX org_state_idx(subject_org,state)"); e != nil {
			return e
		}
	}
	for _, column := range []struct{ name, ddl string }{
		{"version", "ALTER TABLE workspace_records ADD version BIGINT NOT NULL DEFAULT 1"},
		{"subject_org", ""},
	} {
		if column.ddl == "" {
			continue
		}
		if e := r.DB.QueryRow("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='workspace_records' AND column_name=?", column.name).Scan(&n); e != nil {
			return e
		}
		if n == 0 {
			if _, e := r.DB.Exec(column.ddl); e != nil {
				return e
			}
		}
	}
	return nil
}
func maps(s *State) map[string]any {
	return map[string]any{"organization": &s.Organizations, "member": &s.Members, "batch": &s.Batches, "document": &s.Documents, "anchor": &s.Anchors, "share": &s.Shares, "case": &s.Cases, "command": &s.Commands, "recovery": &s.Recoveries}
}
func records(s *State) map[string]map[string]json.RawMessage {
	out := map[string]map[string]json.RawMessage{}
	for kind, v := range maps(s) {
		b, _ := json.Marshal(v)
		var m map[string]json.RawMessage
		json.Unmarshal(b, &m)
		out[kind] = m
	}
	return out
}
func load(q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, ctx context.Context) (*State, error) {
	rows, e := q.QueryContext(ctx, "SELECT kind,id,payload,version FROM workspace_records")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	raw := map[string]map[string]json.RawMessage{}
	versions := map[string]int64{}
	for rows.Next() {
		var kind, id string
		var b []byte
		var version int64
		if e = rows.Scan(&kind, &id, &b, &version); e != nil {
			return nil, e
		}
		if raw[kind] == nil {
			raw[kind] = map[string]json.RawMessage{}
		}
		raw[kind][id] = append([]byte{}, b...)
		versions[kind+"\x00"+id] = version
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	s := NewState()
	s.versions = versions
	for k, target := range maps(s) {
		b, _ := json.Marshal(raw[k])
		if raw[k] != nil {
			if e = json.Unmarshal(b, target); e != nil {
				return nil, fmt.Errorf("invalid %s records: %w", k, e)
			}
		}
	}
	return s, nil
}
func (r *Repository) Read(ctx context.Context) (*State, error) { return load(r.DB, ctx) }

// Unit stages only SQL effects. Domain validation and external calls finish
// before the short commit transaction begins.
type statement struct {
	query string
	args  []any
}
type Unit struct{ statements []statement }

func (u *Unit) Exec(q string, args ...any) (sql.Result, error) {
	u.statements = append(u.statements, statement{q, args})
	return nil, nil
}

var ErrConflict = errors.New("concurrent workspace change; retry operation")

func (r *Repository) With(ctx context.Context, fn func(*State, *Unit) error) error {
	for attempt := 0; attempt < 4; attempt++ {
		e := r.withOnce(ctx, fn)
		if !errors.Is(e, ErrConflict) {
			return e
		}
	}
	return ErrConflict
}
func (r *Repository) withOnce(ctx context.Context, fn func(*State, *Unit) error) error {
	s, e := r.Read(ctx)
	if e != nil {
		return e
	}
	before := records(s)
	unit := &Unit{}
	if e = fn(s, unit); e != nil {
		return e
	}
	changes := map[string]json.RawMessage{}
	fences := map[string]bool{}
	for kind, items := range records(s) {
		for id, b := range items {
			if !bytes.Equal(before[kind][id], b) {
				key := kind + "\x00" + id
				changes[key] = b
				fences[key] = true
			}
		}
	}
	// Authorization records are read fences: an eligibility change during I/O
	// cannot silently commit a grant based on the previous snapshot.
	for key := range s.versions {
		if strings.HasPrefix(key, "member\x00") || strings.HasPrefix(key, "organization\x00") {
			fences[key] = true
		}
	}
	keys := []string{}
	for key := range fences {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	tx, e := r.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, key := range keys {
		parts := strings.SplitN(key, "\x00", 2)
		old, existed := s.versions[key]
		if existed {
			var version int64
			if e = tx.QueryRowContext(ctx, "SELECT version FROM workspace_records WHERE kind=? AND id=? FOR UPDATE", parts[0], parts[1]).Scan(&version); e != nil {
				if errors.Is(e, sql.ErrNoRows) {
					return ErrConflict
				}
				return e
			}
			if version != old {
				return ErrConflict
			}
		}
		if b, changed := changes[key]; changed {
			if existed {
				_, e = tx.ExecContext(ctx, "UPDATE workspace_records SET payload=?,version=version+1 WHERE kind=? AND id=? AND version=?", string(b), parts[0], parts[1], old)
			} else {
				_, e = tx.ExecContext(ctx, "INSERT INTO workspace_records(kind,id,payload,version) VALUES(?,?,?,1)", parts[0], parts[1], string(b))
			}
			if e != nil {
				if strings.Contains(e.Error(), "Duplicate entry") {
					return ErrConflict
				}
				return e
			}
		}
	}
	for _, q := range unit.statements {
		if _, e = tx.ExecContext(ctx, q.query, q.args...); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func audit(tx *Unit, actor, action, id string, detail any) error {
	b, e := json.Marshal(detail)
	if e != nil {
		return e
	}
	_, e = tx.Exec("INSERT INTO workspace_audit(actor,action,object_id,detail) VALUES(?,?,?,?)", actor, action, id, string(b))
	return e
}
