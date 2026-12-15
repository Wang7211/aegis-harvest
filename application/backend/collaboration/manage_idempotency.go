package collaboration

import (
	"backend/secure"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

func manageRequestID(ctx context.Context, uid, action string) string {
	key, _ := ctx.Value(requestKey{}).(string)
	if key == "" {
		return ""
	}
	return "manage_" + secure.Digest(body([]string{uid, action, key}))[:48]
}
func (s *Service) resumeKnownManage(ctx context.Context, uid, action string, input json.RawMessage) (any, bool, error) {
	id := manageRequestID(ctx, uid, action)
	if id == "" {
		return nil, false, nil
	}
	var saved []byte
	var actor, storedAction, target, doc string
	e := s.Repo.DB.QueryRowContext(ctx, "SELECT actor,action,input,target_user,document_id FROM workspace_jobs WHERE id=?", id).Scan(&actor, &storedAction, &saved, &target, &doc)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, false, nil
	}
	if e != nil {
		return nil, true, e
	}
	if actor != uid || storedAction != action {
		return nil, true, errors.New("idempotency key collision")
	}
	same := false
	if governanceAction(action) {
		var a, b governanceInput
		json.Unmarshal(saved, &a)
		json.Unmarshal(input, &b)
		same = a.ID == b.ID && a.User == b.User && a.Reason == b.Reason
	} else {
		var a, b any
		json.Unmarshal(saved, &a)
		json.Unmarshal(input, &b)
		same = string(body(a)) == string(body(b))
	}
	if !same {
		return nil, true, errors.New("idempotency key reused with different input")
	}
	if governanceAction(action) {
		out, e := s.executeGovernance(ctx, uid, action, saved)
		return out, true, e
	}
	authorized := context.WithValue(ctx, revocationContextKey{}, revocationAuthorization{uid, action, target, doc})
	out, e := s.runJob(authorized, id, func(work context.Context) (any, error) { return s.manage(work, uid, action, saved) })
	return out, true, e
}
