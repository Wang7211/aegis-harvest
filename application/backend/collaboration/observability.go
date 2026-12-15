package collaboration

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"sort"
	"sync"
	"time"
)

type observation struct {
	Route        string  `json:"route"`
	Milliseconds float64 `json:"ms"`
	Success      bool    `json:"success"`
}
type observations struct {
	mutex  sync.Mutex
	recent []observation
}

func (s *Service) observe(c *gin.Context) {
	start := time.Now()
	c.Next()
	route := c.Request.Method + " " + c.FullPath()
	if action := c.Param("action"); action != "" && len(action) < 80 {
		route += " [" + action + "]"
	}
	entry := observation{route, float64(time.Since(start).Microseconds()) / 1000, c.Writer.Status() < 400}
	if c.Writer.Status() >= 400 && (c.FullPath() == "/api/workspace/documents/:id/tickets" || c.FullPath() == "/api/workspace/documents/:id/bundle") {
		_ = s.accessAudit(c.Request.Context(), c.GetString("userID"), "access.denied", c.Param("id"), map[string]any{"route": c.FullPath()})
	}
	s.Observations.mutex.Lock()
	defer s.Observations.mutex.Unlock()
	s.Observations.recent = append(s.Observations.recent, entry)
	if len(s.Observations.recent) > 200 {
		s.Observations.recent = s.Observations.recent[len(s.Observations.recent)-200:]
	}
}
func (s *Service) accessAudit(ctx context.Context, uid, action, object string, detail any) error {
	b, e := json.Marshal(detail)
	if e != nil {
		return e
	}
	_, e = s.Repo.DB.ExecContext(ctx, "INSERT INTO workspace_audit(actor,action,object_id,detail) VALUES(?,?,?,?)", uid, action, object, string(b))
	return e
}
func (s *Service) metrics(ctx context.Context, uid string) (any, error) {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	m := st.Members[uid]
	if m == nil || !m.Admin {
		return nil, errors.New("platform administrator required")
	}
	s.Observations.mutex.Lock()
	recent := append([]observation{}, s.Observations.recent...)
	s.Observations.mutex.Unlock()
	type group struct {
		Route    string  `json:"route"`
		Count    int     `json:"count"`
		Failures int     `json:"failures"`
		Average  float64 `json:"averageMs"`
		P95      float64 `json:"p95Ms"`
		samples  []float64
	}
	grouped := map[string]*group{}
	for _, v := range recent {
		g := grouped[v.Route]
		if g == nil {
			g = &group{Route: v.Route}
			grouped[v.Route] = g
		}
		g.Count++
		if !v.Success {
			g.Failures++
		}
		g.Average += v.Milliseconds
		g.samples = append(g.samples, v.Milliseconds)
	}
	groups := []*group{}
	for _, g := range grouped {
		sort.Float64s(g.samples)
		g.Average /= float64(g.Count)
		g.P95 = g.samples[(g.Count*95+99)/100-1]
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Route < groups[j].Route })
	var pending int
	if e = s.Repo.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM workspace_jobs WHERE state='pending'").Scan(&pending); e != nil {
		return nil, e
	}
	anchored, bytes, anchors := 0, 0, 0
	for _, d := range st.Documents {
		if d.State == "anchored" {
			anchored++
			bytes += d.Size + 16
		}
	}
	for _, a := range st.Anchors {
		if a.Epoch > 0 {
			anchors++
		}
	}
	rows, e := s.Repo.DB.QueryContext(ctx, `SELECT action,COUNT(*),AVG(JSON_EXTRACT(detail,'$.payloadBytes')+0),SUM(COALESCE(JSON_EXTRACT(detail,'$.anchorCount')+0,0)) FROM workspace_audit WHERE JSON_EXTRACT(detail,'$.payloadBytes') IS NOT NULL GROUP BY action ORDER BY action`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	ledger := []map[string]any{}
	for rows.Next() {
		var action string
		var count, objects int
		var average float64
		if e = rows.Scan(&action, &count, &average, &objects); e != nil {
			return nil, e
		}
		ledger = append(ledger, map[string]any{"action": action, "count": count, "averagePayloadBytes": average, "objects": objects})
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	return map[string]any{"window": len(recent), "windowLimit": 200, "routes": groups, "ledger": ledger, "pendingRevocations": pending, "anchoredDocuments": anchored, "cipherBytes": bytes, "anchors": anchors, "batches": len(st.Batches)}, nil
}
