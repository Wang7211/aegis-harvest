package collaboration

import (
	"backend/secure"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type locksKey struct{}

func (r *Repository) Lock(ctx context.Context, keys ...string) (context.Context, func(), error) {
	held, _ := ctx.Value(locksKey{}).(map[string]bool)
	next := map[string]bool{}
	for k, v := range held {
		next[k] = v
	}
	sort.Strings(keys)
	releases := []func(){}
	release := func() {
		for i := len(releases) - 1; i >= 0; i-- {
			releases[i]()
		}
	}
	for _, key := range keys {
		if next[key] {
			continue
		}
		conn, e := r.DB.Conn(ctx)
		if e != nil {
			release()
			return ctx, func() {}, e
		}
		name := "ft:" + secure.Digest([]byte(key))[:60]
		var ok int
		if e = conn.QueryRowContext(ctx, "SELECT GET_LOCK(?,30)", name).Scan(&ok); e != nil || ok != 1 {
			conn.Close()
			release()
			return ctx, func() {}, fmt.Errorf("aggregate lock unavailable: %w", e)
		}
		next[key] = true
		releases = append(releases, func() {
			cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, _ = conn.ExecContext(cleanup, "DO RELEASE_LOCK(?)", name)
			conn.Close()
		})
	}
	return context.WithValue(ctx, locksKey{}, next), release, nil
}
func (s *Service) operationLocks(ctx context.Context, uid, action string, input json.RawMessage) (context.Context, func(), error) {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return ctx, func() {}, e
	}
	var in struct{ ID, User, DocumentID string }
	json.Unmarshal(input, &in)
	keys := []string{}
	addMember := func(uid string) {
		if m := st.Members[uid]; m != nil && m.Org != "" {
			keys = append(keys, "1org:"+m.Org)
		} else if uid != "" {
			keys = append(keys, "1identity:"+uid)
		}
	}
	addMember(uid)
	addMember(in.User)
	if st.Organizations[in.ID] != nil {
		keys = append(keys, "1org:"+in.ID)
	}
	if r := st.Shares[in.ID]; r != nil {
		in.DocumentID = r.DocumentID
		addMember(r.User)
	}
	if d := st.Documents[in.DocumentID]; d != nil {
		keys = append(keys, "1org:"+d.Org)
	}
	locked, release, e := s.Repo.Lock(ctx, keys...)
	if e != nil {
		return ctx, func() {}, e
	}
	if e = s.governanceFence(locked, keys); e != nil {
		release()
		return ctx, func() {}, e
	}
	return locked, release, nil
}
func (s *Service) governanceFence(ctx context.Context, keys []string) error {
	op, _ := ctx.Value(operationKey{}).(string)
	for _, key := range keys {
		if !strings.HasPrefix(key, "1org:") {
			continue
		}
		var first string
		e := s.Repo.DB.QueryRowContext(ctx, "SELECT id FROM workspace_jobs WHERE subject_org=? AND (state='pending' OR (state='failed' AND external_started=TRUE)) AND action IN ('organization.suspend','organization.resume','organization.exit','organization.transfer','member.restore','manage:organization.approve','manage:organization.renew','manage:member.approve','manage:member.reject') ORDER BY created_at,id LIMIT 1", strings.TrimPrefix(key, "1org:")).Scan(&first)
		if errors.Is(e, sql.ErrNoRows) {
			continue
		}
		if e != nil {
			return e
		}
		if first != op {
			return errors.New("enterprise governance synchronization pending")
		}
	}
	return nil
}
