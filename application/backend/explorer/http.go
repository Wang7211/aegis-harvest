package explorer

import (
	"backend/pkg"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var hexID = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
var entityID = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)

func reply(c *gin.Context, data any, err error) {
	if err != nil {
		status, msg := http.StatusServiceUnavailable, "查询暂不可用，请稍后重试"
		if errors.Is(err, sql.ErrNoRows) {
			status, msg = 404, "未找到已索引的记录；请检查编号和账本同步进度"
		}
		c.JSON(status, gin.H{"code": status, "message": msg})
		return
	}
	c.JSON(200, gin.H{"code": 200, "data": data, "message": "success"})
}
func bad(c *gin.Context, msg string) { c.AbortWithStatusJSON(400, gin.H{"code": 400, "message": msg}) }
func pagination(c *gin.Context) (int, int, bool) {
	p, e := strconv.Atoi(c.DefaultQuery("page", "1"))
	n, f := strconv.Atoi(c.DefaultQuery("size", "20"))
	if e != nil || f != nil || p < 1 || p > 1000000 || n < 1 || n > 50 {
		bad(c, "分页参数无效")
		return 0, 0, false
	}
	return p, n, true
}
func (s *Service) Routes(r *gin.Engine) {
	g := r.Group("/api/explorer")
	slots := make(chan struct{}, 12)
	g.Use(func(c *gin.Context) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
			c.Next()
		default:
			c.AbortWithStatusJSON(429, gin.H{"code": 429, "message": "查询繁忙，请稍后重试"})
		}
	})
	g.GET("/summary", func(c *gin.Context) { v, e := s.summary(c.Request.Context()); reply(c, v, e) })
	g.GET("/consensus", func(c *gin.Context) { v, e := s.consensus(c.Request.Context()); reply(c, v, e) })
	g.GET("/blocks", func(c *gin.Context) {
		p, n, ok := pagination(c)
		if !ok {
			return
		}
		v, e := s.page(c.Request.Context(), "explorer_blocks", "1=1", nil, p, n)
		reply(c, v, e)
	})
	g.GET("/blocks/:number", func(c *gin.Context) {
		n, e := strconv.ParseUint(c.Param("number"), 10, 64)
		if e != nil {
			bad(c, "区块号必须是非负整数")
			return
		}
		v, e := s.one(c.Request.Context(), `SELECT body FROM explorer_blocks WHERE number=?`, n)
		reply(c, v, e)
	})
	g.GET("/transactions", func(c *gin.Context) { s.transactions(c, false) })
	g.GET("/transactions/:id", func(c *gin.Context) {
		id := c.Param("id")
		if !hexID.MatchString(id) {
			bad(c, "交易编号必须是 64 位十六进制字符串")
			return
		}
		v, e := s.one(c.Request.Context(), `SELECT body FROM explorer_transactions WHERE tx_id=? LIMIT 1`, strings.ToLower(id))
		reply(c, v, e)
	})
	g.GET("/anchors", func(c *gin.Context) { s.transactions(c, true) })
	g.GET("/anchors/:id", func(c *gin.Context) {
		id := c.Param("id")
		if !entityID.MatchString(id) {
			bad(c, "存储 BID 无效")
			return
		}
		p, n, ok := pagination(c)
		if !ok {
			return
		}
		latest, e := s.one(c.Request.Context(), `SELECT body FROM explorer_transactions WHERE anchor_id=? AND valid=1 ORDER BY epoch DESC LIMIT 1`, id)
		if e != nil {
			reply(c, nil, e)
			return
		}
		versions, e := s.page(c.Request.Context(), "explorer_transactions", "anchor_id=? AND valid=1", []any{id}, p, n)
		reply(c, gin.H{"latest": latest, "versions": versions}, e)
	})
	g.GET("/search", s.search)
	g.POST("/verify", s.verify)
}
func (s *Service) transactions(c *gin.Context, anchors bool) {
	p, n, ok := pagination(c)
	if !ok {
		return
	}
	where := "1=1"
	args := []any{}
	if anchors {
		where = `valid=1 AND anchor_id<>'' AND NOT EXISTS (SELECT 1 FROM explorer_transactions newer WHERE newer.anchor_id=explorer_transactions.anchor_id AND newer.valid=1 AND newer.epoch>explorer_transactions.epoch)`
	}
	if v := c.Query("category"); v != "" {
		switch v {
		case "supply", "quality", "processing", "logistics", "sales", "anchoring", "exception", "governance":
		default:
			bad(c, "业务类别无效")
			return
		}
		where += " AND category=?"
		args = append(args, v)
	}
	if v := c.Query("status"); v != "" {
		switch v {
		case "valid":
			where += " AND valid=1"
		case "invalid":
			where += " AND valid=0 AND JSON_UNQUOTE(JSON_EXTRACT(body,'$.validation'))<>'UNKNOWN'"
		default:
			bad(c, "交易状态无效")
			return
		}
	}
	if v := c.Query("batch"); v != "" {
		if !entityID.MatchString(v) {
			bad(c, "业务批次编号无效")
			return
		}
		where += " AND batch_id=?"
		args = append(args, v)
	}
	v, e := s.page(c.Request.Context(), "explorer_transactions", where, args, p, n)
	reply(c, v, e)
}
func (s *Service) search(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	ctx := c.Request.Context()
	if len(q) == 0 || len(q) > 100 {
		bad(c, "请输入区块号、哈希、交易编号、业务批次编号或存储 BID")
		return
	}
	if hexID.MatchString(q) {
		q = strings.ToLower(q)
		v, e := s.one(ctx, `SELECT body FROM explorer_transactions WHERE tx_id=? LIMIT 1`, q)
		if e == nil {
			reply(c, gin.H{"kind": "transaction", "record": v}, nil)
			return
		}
		if !errors.Is(e, sql.ErrNoRows) {
			reply(c, nil, e)
			return
		}
		v, e = s.one(ctx, `SELECT body FROM explorer_blocks WHERE hash=?`, q)
		reply(c, gin.H{"kind": "block", "record": v}, e)
		return
	}
	if n, e := strconv.ParseUint(q, 10, 64); e == nil {
		v, e := s.one(ctx, `SELECT body FROM explorer_blocks WHERE number=?`, n)
		reply(c, gin.H{"kind": "block", "record": v}, e)
		return
	}
	if !entityID.MatchString(q) {
		bad(c, "编号格式无效")
		return
	}
	v, e := s.one(ctx, `SELECT body FROM explorer_transactions WHERE anchor_id=? AND valid=1 ORDER BY epoch DESC LIMIT 1`, q)
	if e == nil {
		reply(c, gin.H{"kind": "anchor", "record": v}, nil)
		return
	}
	if !errors.Is(e, sql.ErrNoRows) {
		reply(c, nil, e)
		return
	}
	p, e := s.page(ctx, "explorer_transactions", "batch_id=?", []any{q}, 1, 20)
	if e == nil && p.Total == 0 {
		e = sql.ErrNoRows
	}
	reply(c, gin.H{"kind": "batch", "batchId": q, "records": p}, e)
}

type Proof struct {
	Hash string `json:"hash"`
	Left bool   `json:"left"`
}
type Verification struct {
	TxID   string   `json:"txId"`
	Fields []string `json:"fields"`
	Proof  []Proof  `json:"proof"`
}

func proofRoot(v Verification) (string, error) {
	if len(v.Fields) != 16 || len(v.Proof) > 16 {
		return "", fmt.Errorf("需要 16 个对象字段及最多 16 层证明")
	}
	for _, f := range v.Fields {
		if len(f) > 4096 {
			return "", fmt.Errorf("对象字段过长")
		}
	}
	// encoding/json escapes HTML by default; use the same canonical JSON encoding
	// as the existing anchoring implementation (Go's json.Marshal).
	raw, e := json.Marshal(v.Fields)
	if e != nil {
		return "", e
	}
	hash := sha256.Sum256(append([]byte("leaf:"), raw...))
	root := hex.EncodeToString(hash[:])
	for _, p := range v.Proof {
		if !hexID.MatchString(p.Hash) {
			return "", fmt.Errorf("证明包含无效哈希")
		}
		left, right := root, strings.ToLower(p.Hash)
		if p.Left {
			left, right = right, left
		}
		hash = sha256.Sum256([]byte("node:" + left + right))
		root = hex.EncodeToString(hash[:])
	}
	return root, nil
}
func (s *Service) verify(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 80<<10)
	var input Verification
	if e := c.ShouldBindJSON(&input); e != nil {
		bad(c, "证明 JSON 无效或超过大小限制")
		return
	}
	if !hexID.MatchString(input.TxID) {
		bad(c, "请指定链上锚定交易编号")
		return
	}
	root, e := proofRoot(input)
	if e != nil {
		bad(c, e.Error())
		return
	}
	r, e := pkg.OpenLedgerReader()
	if e != nil {
		reply(c, nil, e)
		return
	}
	defer r.Close()
	tx, e := r.Transaction(c.Request.Context(), strings.ToLower(input.TxID))
	if e != nil {
		reply(c, nil, e)
		return
	}
	if !tx.Valid || tx.Anchor == nil {
		bad(c, "指定交易不是有效锚定交易")
		return
	}
	matched := root == tx.Anchor.Root && input.Fields[12] == tx.Anchor.ID
	reply(c, gin.H{"matched": matched, "computedRoot": root, "anchor": tx.Anchor, "txId": tx.TxID, "blockNumber": tx.BlockNumber, "scope": "仅核验指定历史锚定版本的 Merkle 包含性；不验证文件内容、发布者签名或当前解密权限"}, nil)
}
