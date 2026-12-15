package collaboration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	_ "github.com/go-sql-driver/mysql"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestMySQLShortTransactionsAndRecovery(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" && os.Getenv("RUN_MYSQL_INTEGRATION") == "1" {
		dsn = "root:" + os.Getenv("MYSQL_PASSWORD") + "@tcp(mysql:3306)/fabrictrace?charset=utf8mb4&parseTime=true"
	}
	if dsn == "" {
		t.Skip("real MySQL integration DSN required")
	}
	db, e := sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	r := &Repository{DB: db}
	s := &Service{Repo: r}
	ctx := context.Background()
	if e = r.Init(); e != nil {
		t.Fatal(e)
	}
	if e = s.initJobs(); e != nil {
		t.Fatal(e)
	}
	prefix := fmt.Sprintf("repo_test_%d", time.Now().UnixNano())
	defer db.Exec("DELETE FROM workspace_records WHERE id LIKE ?", prefix+"%")
	defer db.Exec("DELETE FROM workspace_jobs WHERE id LIKE ?", prefix+"%")
	for _, id := range []string{"a", "b"} {
		if e = r.With(ctx, func(st *State, u *Unit) error { st.Batches[prefix+id] = &Batch{ID: prefix + id}; return nil }); e != nil {
			t.Fatal(e)
		}
	}
	t.Run("slow external phase does not hold transaction", func(t *testing.T) {
		entered, release := make(chan struct{}), make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- r.With(ctx, func(st *State, u *Unit) error {
				close(entered)
				<-release
				st.Batches[prefix+"a"].Quantity++
				return nil
			})
		}()
		<-entered
		start := time.Now()
		e := r.With(ctx, func(st *State, u *Unit) error { st.Batches[prefix+"b"].Quantity++; return nil })
		close(release)
		if e != nil {
			t.Fatal(e)
		}
		if time.Since(start) > time.Second {
			t.Fatal("unrelated write blocked by external phase")
		}
		if e = <-done; e != nil {
			t.Fatal(e)
		}
	})
	t.Run("compare and swap prevents lost updates", func(t *testing.T) {
		start, release := make(chan struct{}, 2), make(chan struct{})
		done := make(chan error, 2)
		for i := 0; i < 2; i++ {
			go func() {
				first := true
				done <- r.With(ctx, func(st *State, u *Unit) error {
					if first {
						first = false
						start <- struct{}{}
						<-release
					}
					st.Batches[prefix+"a"].Quantity++
					return nil
				})
			}()
		}
		<-start
		<-start
		close(release)
		for i := 0; i < 2; i++ {
			if e := <-done; e != nil {
				t.Fatal(e)
			}
		}
		st, e := r.Read(ctx)
		if e != nil || st.Batches[prefix+"a"].Quantity != 3 {
			t.Fatal("lost update", e)
		}
	})
	t.Run("membership change fences stale authorization", func(t *testing.T) {
		uid, org := prefix+"user", prefix+"org"
		if e = r.With(ctx, func(st *State, u *Unit) error {
			st.Organizations[org] = &Organization{ID: org, Status: "approved"}
			st.Members[uid] = &Member{ID: uid, Org: org, Status: "active"}
			return nil
		}); e != nil {
			t.Fatal(e)
		}
		entered, release := make(chan struct{}), make(chan struct{})
		done := make(chan error, 1)
		go func() {
			first := true
			done <- r.With(ctx, func(st *State, u *Unit) error {
				if !active(st, st.Members[uid]) {
					return errors.New("authorization changed")
				}
				if first {
					first = false
					close(entered)
					<-release
				}
				st.Batches[prefix+"a"].Title = "unauthorized"
				return nil
			})
		}()
		<-entered
		if e = r.With(ctx, func(st *State, u *Unit) error { st.Members[uid].Status = "disabled"; return nil }); e != nil {
			t.Fatal(e)
		}
		close(release)
		if e = <-done; e == nil {
			t.Fatal("stale authorization committed")
		}
		st, _ := r.Read(ctx)
		if st.Batches[prefix+"a"].Title == "unauthorized" {
			t.Fatal("grant bypassed membership fence")
		}
	})
	t.Run("lease excludes duplicate worker and replays result", func(t *testing.T) {
		id := prefix + "job"
		db.Exec("INSERT INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,'test','test','','','{}','pending')", id)
		entered, release := make(chan struct{}), make(chan struct{})
		done := make(chan error, 1)
		var calls atomic.Int32
		go func() {
			_, e := s.runJob(ctx, id, func(context.Context) (any, error) {
				calls.Add(1)
				close(entered)
				<-release
				return map[string]string{"status": "applied"}, nil
			})
			done <- e
		}()
		<-entered
		if _, e = s.runJob(ctx, id, func(context.Context) (any, error) { calls.Add(1); return nil, nil }); !errors.Is(e, errJobBusy) {
			t.Fatal("duplicate worker acquired lease", e)
		}
		close(release)
		if e = <-done; e != nil {
			t.Fatal(e)
		}
		out, e := s.runJob(ctx, id, func(context.Context) (any, error) { calls.Add(1); return nil, nil })
		if e != nil || out == nil || calls.Load() != 1 {
			t.Fatal("completed job replayed side effects", e)
		}
	})
	t.Run("failure persists exponential retry state", func(t *testing.T) {
		id := prefix + "retry"
		db.Exec("INSERT INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,'test','test','','','{}','pending')", id)
		s.runJob(ctx, id, func(context.Context) (any, error) { return nil, errors.New("network timeout") })
		var state string
		var attempts, delayed int
		if e = db.QueryRow("SELECT state,attempts,next_retry>NOW() FROM workspace_jobs WHERE id=?", id).Scan(&state, &attempts, &delayed); e != nil || state != "pending" || attempts != 1 || delayed != 1 {
			t.Fatal("missing retry state", e)
		}
		called := false
		s.runJob(ctx, id, func(context.Context) (any, error) { called = true; return nil, nil })
		if called {
			t.Fatal("backoff ignored")
		}
		db.Exec("UPDATE workspace_jobs SET next_retry=NOW() WHERE id=?", id)
		if _, e = s.runJob(ctx, id, func(context.Context) (any, error) { return true, nil }); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("registry queue avoids mutual waiting and preserves uncertain effects", func(t *testing.T) {
		org := prefix + "queueorg"
		first, second := prefix+"queuea", prefix+"queueb"
		for _, id := range []string{first, second} {
			if _, e := db.Exec("INSERT INTO workspace_jobs(id,actor,action,target_user,document_id,subject_org,input,state,created_at) VALUES(?,'test','organization.suspend','','',?,'{}','pending','2026-01-01 00:00:00')", id, org); e != nil {
				t.Fatal(e)
			}
		}
		a := context.WithValue(ctx, operationKey{}, first)
		b := context.WithValue(ctx, operationKey{}, second)
		keys := []string{"1org:" + org}
		if e := s.governanceFence(a, keys); e != nil {
			t.Fatal("first queue entry blocked", e)
		}
		if e := s.governanceFence(b, keys); e == nil {
			t.Fatal("later conflicting operation bypassed queue")
		}
		db.Exec("UPDATE workspace_jobs SET state='failed' WHERE id=?", first)
		if e := s.governanceFence(b, keys); e != nil {
			t.Fatal("validation-only failure blocked next operation", e)
		}
		db.Exec("UPDATE workspace_jobs SET external_started=TRUE WHERE id=?", first)
		if e := s.governanceFence(b, keys); e == nil {
			t.Fatal("uncertain external effect bypassed without recovery")
		}
		db.Exec("UPDATE workspace_jobs SET state='done' WHERE id=?", first)
		if e := s.governanceFence(b, keys); e != nil {
			t.Fatal("completed effect did not release queue", e)
		}
	})

}
