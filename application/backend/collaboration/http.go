package collaboration

import (
	"backend/pkg"
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"time"
)

func respond(c *gin.Context, data any, e error) {
	if e != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": e.Error()})
		return
	}
	c.JSON(200, gin.H{"code": 200, "data": data, "message": "success"})
}
func input(c *gin.Context) (json.RawMessage, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 48<<20)
	var b json.RawMessage
	e := json.NewDecoder(c.Request.Body).Decode(&b)
	return b, e
}
func (s *Service) Routes(r *gin.Engine, auth gin.HandlerFunc) {
	g := r.Group("/api/workspace", auth)
	g.Use(s.observe)
	g.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), interactiveKey{}, true))
		c.Next()
	})
	g.GET("/records/:kind", func(c *gin.Context) {
		v, e := s.pageRecords(c.Request.Context(), c.GetString("userID"), c.Param("kind"), c.Query("status"), pageNumber(c.Query("page"), 1, 100000), pageNumber(c.Query("size"), 20, 100))
		respond(c, v, e)
	})
	g.GET("/jobs", func(c *gin.Context) {
		v, e := s.jobs(c.Request.Context(), c.GetString("userID"), pageNumber(c.Query("page"), 1, 100000), pageNumber(c.Query("size"), 20, 100))
		respond(c, v, e)
	})
	g.POST("/jobs/:id/retry", func(c *gin.Context) {
		e := s.retryJob(c.Request.Context(), c.GetString("userID"), c.Param("id"))
		respond(c, e == nil, e)
	})
	g.GET("/metrics", func(c *gin.Context) { v, e := s.metrics(c.Request.Context(), c.GetString("userID")); respond(c, v, e) })
	g.GET("/anchors/:id/versions/:epoch", func(c *gin.Context) {
		st, e := s.Repo.Read(c.Request.Context())
		if e != nil {
			respond(c, nil, e)
			return
		}
		m := st.Members[c.GetString("userID")]
		if m == nil || (!m.Admin && !active(st, m)) {
			respond(c, nil, fmt.Errorf("approved member required"))
			return
		}
		raw, e := pkg.WorkspaceQuery("GetWorkspaceAnchorVersion", c.Param("id"), c.Param("epoch"))
		if e != nil {
			respond(c, nil, e)
			return
		}
		respond(c, json.RawMessage(raw), nil)
	})
	g.GET("", func(c *gin.Context) { v, e := s.View(c.Request.Context(), c.GetString("userID")); respond(c, v, e) })
	g.POST("/identity", func(c *gin.Context) {
		var v struct {
			PublicKey string          `json:"publicKey"`
			Wallet    json.RawMessage `json:"wallet"`
		}
		if e := c.ShouldBindJSON(&v); e != nil {
			respond(c, nil, e)
			return
		}
		e := s.Enroll(c.Request.Context(), c.GetString("userID"), v.PublicKey, v.Wallet)
		respond(c, true, e)
	})
	g.POST("/identity/recover", func(c *gin.Context) {
		b, e := input(c)
		if e != nil {
			respond(c, nil, e)
			return
		}
		v, e := s.RequestRecovery(c.Request.Context(), c.GetString("userID"), b)
		respond(c, v, e)
	})
	g.POST("/manage/:action", func(c *gin.Context) {
		if e := validateRequestKey(c.GetHeader("Idempotency-Key")); e != nil {
			respond(c, nil, e)
			return
		}
		b, e := input(c)
		if e != nil {
			respond(c, nil, e)
			return
		}
		ctx := context.WithValue(c.Request.Context(), requestKey{}, c.GetHeader("Idempotency-Key"))
		v, e := s.Manage(ctx, c.GetString("userID"), c.Param("action"), b)
		respond(c, v, e)
	})
	g.POST("/documents/reserve", func(c *gin.Context) {
		b, e := input(c)
		if e != nil {
			respond(c, nil, e)
			return
		}
		v, e := s.Reserve(c.Request.Context(), c.GetString("userID"), b)
		respond(c, v, e)
	})
	g.POST("/documents/upload", func(c *gin.Context) {
		b, e := input(c)
		if e != nil {
			respond(c, nil, e)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 150*time.Second)
		defer cancel()
		v, e := s.Upload(ctx, c.GetString("userID"), b)
		respond(c, v, e)
	})
	g.GET("/documents/:id/tickets", func(c *gin.Context) {
		v, e := s.Tickets(c.Request.Context(), c.GetString("userID"), c.Param("id"))
		respond(c, v, e)
	})
	g.GET("/documents/:id/bundle", func(c *gin.Context) {
		v, e := s.Bundle(c.Request.Context(), c.GetString("userID"), c.Param("id"))
		respond(c, v, e)
	})
	g.POST("/prepare/:action", func(c *gin.Context) {
		b, e := input(c)
		if e != nil {
			respond(c, nil, e)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 150*time.Second)
		defer cancel()
		v, e := s.Prepare(ctx, c.GetString("userID"), c.Param("action"), b)
		respond(c, v, e)
	})
	g.POST("/commit", func(c *gin.Context) {
		var in struct {
			CommandID string `json:"commandId"`
			Signature string `json:"signature"`
		}
		if e := c.ShouldBindJSON(&in); e != nil {
			respond(c, nil, e)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 150*time.Second)
		defer cancel()
		v, e := s.Commit(ctx, c.GetString("userID"), in.CommandID, in.Signature)
		respond(c, v, e)
	})
	g.GET("/audit", func(c *gin.Context) {
		st, e := s.Repo.Read(c.Request.Context())
		if e != nil {
			respond(c, nil, e)
			return
		}
		m := st.Members[c.GetString("userID")]
		if m == nil {
			respond(c, nil, fmt.Errorf("member profile required"))
			return
		}
		query := "SELECT id,actor,action,object_id,detail,created_at FROM workspace_audit WHERE actor=? ORDER BY id DESC LIMIT 200"
		args := []any{m.ID}
		if m.Admin {
			query = "SELECT id,actor,action,object_id,detail,created_at FROM workspace_audit ORDER BY id DESC LIMIT 200"
			args = nil
		}
		rows, e := s.Repo.DB.QueryContext(c.Request.Context(), query, args...)
		if e != nil {
			respond(c, nil, e)
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id int64
			var actor, action, obj, detail, created string
			if e = rows.Scan(&id, &actor, &action, &obj, &detail, &created); e != nil {
				respond(c, nil, e)
				return
			}
			out = append(out, map[string]any{"id": id, "actor": actor, "action": action, "objectId": obj, "detail": json.RawMessage(detail), "created": created})
		}
		respond(c, out, rows.Err())
	})
	g.GET("/storage", func(c *gin.Context) {
		st, e := s.Repo.Read(c.Request.Context())
		if e != nil {
			respond(c, nil, e)
			return
		}
		m := st.Members[c.GetString("userID")]
		if m == nil || (!m.Admin && !active(st, m)) {
			respond(c, nil, fmt.Errorf("approved member required"))
			return
		}
		v, e := s.Storage.Diagnostics(c.Request.Context())
		if e != nil {
			respond(c, nil, e)
			return
		}
		respond(c, v, nil)
	})
	r.GET("/api/public/batches/:id", func(c *gin.Context) { v, e := s.Public(c.Request.Context(), c.Param("id")); respond(c, v, e) })
}
