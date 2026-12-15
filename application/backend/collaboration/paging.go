package collaboration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func pageNumber(raw string, def, max int) int {
	n, e := strconv.Atoi(raw)
	if e != nil || n < 1 {
		return def
	}
	if n > max {
		return max
	}
	return n
}
func (r *Repository) initIndexes() error {
	columns := map[string]string{"org_key": "$.org", "owner_key": "$.owner", "user_key": "$.user", "batch_key": "$.batchId", "status_key": "$.status", "state_key": "$.state", "actor_key": "$.actor", "org_farmer": "$.participants.farmer", "org_quality": "$.participants.quality", "org_factory": "$.participants.factory", "org_logistics": "$.participants.logistics", "org_shop": "$.participants.shop"}
	for name, path := range columns {
		var n int
		if e := r.DB.QueryRow("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='workspace_records' AND column_name=?", name).Scan(&n); e != nil {
			return e
		}
		if n == 0 {
			if _, e := r.DB.Exec("ALTER TABLE workspace_records ADD " + name + " VARCHAR(100) GENERATED ALWAYS AS (JSON_UNQUOTE(JSON_EXTRACT(payload,'" + path + "'))) STORED, ADD INDEX " + name + "_idx(kind," + name + ",id)"); e != nil {
				return e
			}
		}
	}
	return nil
}
func (s *Service) profile(ctx context.Context, uid string) (*State, *Member, error) {
	st := NewState()
	var raw []byte
	if e := s.Repo.DB.QueryRowContext(ctx, "SELECT payload FROM workspace_records WHERE kind='member' AND id=?", uid).Scan(&raw); e != nil {
		return nil, nil, e
	}
	var m Member
	if e := json.Unmarshal(raw, &m); e != nil {
		return nil, nil, e
	}
	st.Members[uid] = &m
	if m.Org != "" {
		if e := s.Repo.DB.QueryRowContext(ctx, "SELECT payload FROM workspace_records WHERE kind='organization' AND id=?", m.Org).Scan(&raw); e != nil {
			return nil, nil, e
		}
		var o Organization
		if e := json.Unmarshal(raw, &o); e != nil {
			return nil, nil, e
		}
		st.Organizations[o.ID] = &o
	}
	return st, &m, nil
}
func participantClause(alias string) string {
	return "(" + alias + ".org_farmer=? OR " + alias + ".org_quality=? OR " + alias + ".org_factory=? OR " + alias + ".org_logistics=? OR " + alias + ".org_shop=?)"
}
func (s *Service) pageRecords(ctx context.Context, uid, kind, status string, page, size int) (any, error) {
	allowed := map[string]bool{"organization": true, "member": true, "batch": true, "document": true, "share": true, "case": true, "command": true, "anchor": true, "recovery": true}
	if !allowed[kind] {
		return nil, errors.New("unsupported record kind")
	}
	st, m, e := s.profile(ctx, uid)
	if e != nil {
		return nil, e
	}
	where := "r.kind=?"
	args := []any{kind}
	addOrg := func() {
		for i := 0; i < 5; i++ {
			args = append(args, m.Org)
		}
	}
	if !m.Admin {
		switch kind {
		case "organization":
		case "member":
			where += " AND (r.id=?"
			args = append(args, uid)
			if active(st, m) {
				where += " OR r.org_key=?"
				args = append(args, m.Org)
			}
			where += ")"
		case "command":
			where += " AND r.actor_key=?"
			args = append(args, uid)
		case "anchor":
			where += " AND r.owner_key=?"
			args = append(args, m.Org)
		case "batch":
			if !active(st, m) {
				where += " AND 1=0"
			} else {
				where += " AND " + participantClause("r")
				addOrg()
			}
		case "document":
			if !active(st, m) {
				where += " AND 1=0"
			} else {
				where += " AND EXISTS (SELECT 1 FROM workspace_records b WHERE b.kind='batch' AND b.id=r.batch_key AND " + participantClause("b") + ")"
				addOrg()
			}
		case "case":
			where += " AND (JSON_UNQUOTE(JSON_EXTRACT(r.payload,'$.reporter'))=?"
			args = append(args, uid)
			if active(st, m) {
				where += " OR EXISTS (SELECT 1 FROM workspace_records b WHERE b.kind='batch' AND b.id=r.batch_key AND " + participantClause("b") + ")"
				addOrg()
			}
			where += ")"
		case "share":
			where += " AND (r.user_key=? OR EXISTS (SELECT 1 FROM workspace_records d WHERE d.kind='document' AND d.id=JSON_UNQUOTE(JSON_EXTRACT(r.payload,'$.documentId')) AND (d.owner_key=?"
			args = append(args, uid, uid)
			if orgManager(st, m, m.Org) {
				where += " OR d.org_key=?"
				args = append(args, m.Org)
			}
			where += ")))"
		case "recovery":
			where += " AND (r.user_key=?"
			args = append(args, uid)
			if orgManager(st, m, m.Org) {
				where += " OR EXISTS(SELECT 1 FROM workspace_records u WHERE u.kind='member' AND u.id=r.user_key AND u.org_key=?)"
				args = append(args, m.Org)
			}
			where += ")"
		}
	}
	if status != "" {
		if len(status) > 30 {
			return nil, errors.New("invalid status filter")
		}
		if kind == "document" || kind == "command" {
			where += " AND r.state_key=?"
		} else {
			where += " AND r.status_key=?"
		}
		args = append(args, status)
	}
	var total int
	if e = s.Repo.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM workspace_records r WHERE "+where, args...).Scan(&total); e != nil {
		return nil, e
	}
	queryArgs := append(append([]any{}, args...), size, (page-1)*size)
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT r.payload FROM workspace_records r WHERE "+where+" ORDER BY r.id DESC LIMIT ? OFFSET ?", queryArgs...)
	if e != nil {
		return nil, e
	}
	raws := [][]byte{}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return nil, e
		}
		raws = append(raws, raw)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := []any{}
	for _, raw := range raws {
		var value map[string]any
		if e = json.Unmarshal(raw, &value); e != nil {
			return nil, e
		}
		delete(value, "wallet")
		if kind == "organization" && !m.Admin && value["id"] != m.Org {
			value["license"] = ""
			value["reviewNote"] = ""
		}
		if kind == "document" {
			var d Document
			json.Unmarshal(raw, &d)
			grants, e := s.Repo.DB.QueryContext(ctx, "SELECT payload FROM workspace_records WHERE kind='share' AND user_key=? AND JSON_UNQUOTE(JSON_EXTRACT(payload,'$.documentId'))=?", uid, d.ID)
			if e != nil {
				return nil, e
			}
			for grants.Next() {
				var b []byte
				var r Share
				if e = grants.Scan(&b); e != nil {
					grants.Close()
					return nil, e
				}
				if json.Unmarshal(b, &r) == nil {
					st.Shares[r.ID] = &r
				}
			}
			grants.Close()
			scope := accessScope(st, &d, uid)
			value["accessScope"] = scope
			value["grants"] = map[string]bool{uid: scope != ""}
		}
		out = append(out, value)
	}
	return map[string]any{"items": out, "total": total, "page": page, "size": size}, nil
}
func validateRequestKey(v string) error {
	if len(v) > 100 || strings.ContainsAny(v, "\r\n") {
		return fmt.Errorf("invalid idempotency key")
	}
	return nil
}
