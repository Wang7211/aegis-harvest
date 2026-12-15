package collaboration

import (
	"backend/pkg"
	"backend/secure"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

func (s *Service) queueTemperatureAlerts(st *State, tx *Unit, documents []string) error {
	for _, id := range documents {
		d := st.Documents[id]
		if d == nil || d.Type != "temperature_csv" || d.Measurement == nil {
			continue
		}
		b := st.Batches[d.BatchID]
		if b == nil || !outOfRange(b, d) {
			continue
		}
		caseID := "case_temp_" + id
		if st.Cases[caseID] == nil {
			st.Cases[caseID] = &Case{ID: caseID, BatchID: b.ID, Reporter: d.Owner, Type: "temperature", Reason: "冷链温度越界，已绑定物流签名摘要，等待质检报告复核", Status: "open", Created: d.Created, DocumentID: id, Min: d.Measurement.Min, Max: d.Measurement.Max}
		}
		if _, e := tx.Exec("INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,?,'temperature.alert','',?,?,'pending')", "temperature_"+id, "exception-service", id, string(body(map[string]string{"documentId": id}))); e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) recoverExceptions(ctx context.Context) {
	rows, e := s.Repo.DB.QueryContext(ctx, "SELECT id,document_id FROM workspace_jobs WHERE state='pending' AND next_retry<=NOW() AND (lease_until IS NULL OR lease_until<NOW()) AND action='temperature.alert' ORDER BY created_at,id LIMIT 20")
	if e != nil {
		return
	}
	type job struct{ id, doc string }
	jobs := []job{}
	for rows.Next() {
		var j job
		if rows.Scan(&j.id, &j.doc) == nil {
			jobs = append(jobs, j)
		}
	}
	rows.Close()
	for _, j := range jobs {
		work, cancel := context.WithTimeout(ctx, 90*time.Second)
		_, e = s.runJob(work, j.id, func(jobctx context.Context) (any, error) {
			snapshot, e := s.Repo.Read(jobctx)
			if e != nil {
				return nil, e
			}
			d := snapshot.Documents[j.doc]
			if d == nil {
				return nil, errors.New("document missing")
			}
			locked, release, e := s.Repo.Lock(jobctx, "2batch:"+d.BatchID)
			if e != nil {
				return nil, e
			}
			defer release()
			return nil, s.Repo.With(locked, func(st *State, tx *Unit) error {
				d := st.Documents[j.doc]
				if d == nil || d.State != "anchored" || d.Measurement == nil || d.ContextDigest != measurementDigest(d.Measurement) {
					return errors.New("anchored signed measurement required")
				}
				b := st.Batches[d.BatchID]
				if b == nil {
					return errors.New("batch missing")
				}
				receipt, queryErr := pkg.WorkspaceQuery("GetWorkspaceReceipt", j.id)
				if queryErr != nil {
					if !strings.Contains(queryErr.Error(), "record not found") {
						return queryErr
					}
					raw, e := pkg.WorkspaceQuery("GetWorkspaceBatch", b.ID)
					if e != nil {
						return e
					}
					var current Batch
					if e = json.Unmarshal([]byte(raw), &current); e != nil {
						return e
					}
					if current.Status == "recalled" {
						_, e = tx.Exec("UPDATE workspace_jobs SET state='done',last_error='' WHERE id=?", j.id)
						return e
					}
					evidence, e := selectEvidence(st, b.ID, b.Participants["logistics"], "temperature_csv", d.ID)
					if e != nil {
						return e
					}
					event := Event{ID: j.id, Action: "temperature.alert", Actor: "exception-service", Org: "platform", BatchID: b.ID, Time: d.Created, Data: body(map[string]any{"evidence": evidence, "aad": d.AAD, "summaryDigest": d.ContextDigest, "outOfRange": true})}
					payload := string(body(event))
					receipt, e = pkg.WorkspaceInvoke(1, "RecordWorkspaceEvent", payload, secure.B64(ed25519.Sign(s.SystemKey, []byte(payload))))
					if e != nil {
						return e
					}
				}
				raw, e := pkg.WorkspaceQuery("GetWorkspaceBatch", b.ID)
				if e != nil {
					return e
				}
				if e = json.Unmarshal([]byte(raw), b); e != nil {
					return e
				}
				if _, e = tx.Exec("UPDATE workspace_jobs SET state='done',last_error='' WHERE id=?", j.id); e != nil {
					return e
				}
				return audit(tx, "exception-service", "temperature.alert", b.ID, map[string]any{"documentId": d.ID, "receipt": receipt})
			})
		})
		cancel()
		if e != nil {
			_, _ = s.Repo.DB.ExecContext(ctx, "UPDATE workspace_jobs SET last_error=? WHERE id=?", e.Error(), j.id)
		}
	}
}
