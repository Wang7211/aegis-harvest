// Package explorer maintains a disposable, public-only projection of Fabric.
package explorer

import (
	"backend/pkg"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"
)

type Service struct {
	DB             *sql.DB
	mu             sync.RWMutex
	info           pkg.BlockchainInfo
	online         bool
	checked        string
	problem        string
	consensusState consensusCache
}

func New(db *sql.DB) (*Service, error) {
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS explorer_blocks (number BIGINT UNSIGNED PRIMARY KEY, hash CHAR(64) NOT NULL UNIQUE, body LONGTEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS explorer_transactions (block_number BIGINT UNSIGNED NOT NULL, position INT NOT NULL, tx_id VARCHAR(64) NOT NULL, category VARCHAR(24) NOT NULL, action VARCHAR(100) NOT NULL, batch_id VARCHAR(100) NOT NULL, anchor_id VARCHAR(100) NOT NULL, epoch INT NOT NULL, valid BOOLEAN NOT NULL, body LONGTEXT NOT NULL, PRIMARY KEY(block_number,position), INDEX tx_lookup(tx_id), INDEX business_lookup(batch_id,block_number), INDEX stage_lookup(category,block_number), INDEX anchor_lookup(anchor_id,valid,epoch))`,
	} {
		if _, err := db.Exec(ddl); err != nil {
			return nil, err
		}
	}
	return &Service{DB: db}, nil
}
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := s.sync(ctx)
		s.mu.Lock()
		s.online = err == nil
		s.checked = time.Now().UTC().Format(time.RFC3339)
		s.problem = ""
		if err != nil {
			s.problem = "账本同步暂不可用，正在重试"
		}
		s.mu.Unlock()
		if err != nil {
			log.Printf("explorer sync: %v", err)
		}
		delay := 2 * time.Second
		if err != nil {
			delay = 10 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
func (s *Service) sync(ctx context.Context) error {
	r, err := pkg.OpenLedgerReader()
	if err != nil {
		return err
	}
	defer r.Close()
	info, err := r.Info(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.info = *info
	s.mu.Unlock()
	var next uint64
	if err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(number)+1,0) FROM explorer_blocks`).Scan(&next); err != nil {
		return err
	}
	if next > info.Height {
		return fmt.Errorf("indexed height exceeds ledger height")
	}
	var previous string
	if next > 0 {
		if err = s.DB.QueryRowContext(ctx, `SELECT hash FROM explorer_blocks WHERE number=?`, next-1).Scan(&previous); err != nil {
			return err
		}
		tip, e := r.Block(ctx, next-1)
		if e != nil {
			return e
		}
		if tip.BlockHash != previous {
			return fmt.Errorf("indexed ledger identity mismatch")
		}
	}
	// Bound each pass; reuse one Gateway connection for the entire batch.
	end := next + 64
	if end > info.Height {
		end = info.Height
	}
	for n := next; n < end; n++ {
		block, e := r.Block(ctx, n)
		if e != nil {
			return e
		}
		if n > 0 && block.PreviousHash != previous {
			return fmt.Errorf("block continuity mismatch at %d", n)
		}
		if e = s.store(ctx, block); e != nil {
			return e
		}
		previous = block.BlockHash
	}
	return nil
}
func (s *Service) store(ctx context.Context, b *pkg.BlockInfo) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO explorer_blocks(number,hash,body) VALUES(?,?,?)`, b.BlockNumber, b.BlockHash, raw); err != nil {
		return err
	}
	for _, t := range b.Transactions {
		raw, err = json.Marshal(t)
		if err != nil {
			return err
		}
		id := ""
		epoch := 0
		if t.Anchor != nil {
			id = t.Anchor.ID
			epoch = t.Anchor.Epoch
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO explorer_transactions(block_number,position,tx_id,category,action,batch_id,anchor_id,epoch,valid,body) VALUES(?,?,?,?,?,?,?,?,?,?)`, t.BlockNumber, t.Index, t.TxID, t.Category, t.Action, t.BatchID, id, epoch, t.Valid, raw); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type Page struct {
	Items []json.RawMessage `json:"items"`
	Total int64             `json:"total"`
	Page  int               `json:"page"`
	Size  int               `json:"size"`
}

func (s *Service) page(ctx context.Context, table, where string, args []any, page, size int) (*Page, error) {
	out := &Page{Items: []json.RawMessage{}, Page: page, Size: size}
	if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE "+where, args...).Scan(&out.Total); err != nil {
		return nil, err
	}
	order := "number DESC"
	if table == "explorer_transactions" {
		order = "block_number DESC,position DESC"
	}
	params := append(append([]any{}, args...), size, (page-1)*size)
	rows, err := s.DB.QueryContext(ctx, "SELECT body FROM "+table+" WHERE "+where+" ORDER BY "+order+" LIMIT ? OFFSET ?", params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, json.RawMessage(b))
	}
	return out, rows.Err()
}
func (s *Service) one(ctx context.Context, query string, args ...any) (json.RawMessage, error) {
	var raw []byte
	err := s.DB.QueryRowContext(ctx, query, args...).Scan(&raw)
	return json.RawMessage(raw), err
}
func (s *Service) summary(ctx context.Context) (map[string]any, error) {
	s.mu.RLock()
	info, online, checked, problem := s.info, s.online, s.checked, s.problem
	s.mu.RUnlock()
	var indexed, total, valid, anchors uint64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM explorer_blocks`).Scan(&indexed); err != nil {
		return nil, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(valid),0),COALESCE(SUM(valid AND anchor_id<>''),0) FROM explorer_transactions`).Scan(&total, &valid, &anchors); err != nil {
		return nil, err
	}
	categories := map[string]int64{}
	rows, err := s.DB.QueryContext(ctx, `SELECT category,COUNT(*) FROM explorer_transactions WHERE valid=1 GROUP BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int64
		if err = rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		categories[k] = n
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	// Missing metadata is UNKNOWN, not an invalid transaction.
	var invalid uint64
	if err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM explorer_transactions WHERE valid=0 AND JSON_UNQUOTE(JSON_EXTRACT(body,'$.validation'))<>'UNKNOWN'`).Scan(&invalid); err != nil {
		return nil, err
	}
	return map[string]any{"channel": "mychannel", "height": info.Height, "currentBlockHash": info.CurrentBlockHash, "indexedBlocks": indexed, "synced": online && indexed == info.Height, "online": online, "checkedAt": checked, "syncMessage": problem, "totalTransactions": total, "validTransactions": valid, "invalidTransactions": invalid, "unknownTransactions": total - valid - invalid, "anchorVersions": anchors, "categories": categories}, nil
}
