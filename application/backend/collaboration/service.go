package collaboration

import (
	"backend/model"
	"backend/pkg"
	"backend/secure"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Service struct {
	RecoveryRunning sync.Map
	Observations    observations
	Repo            *Repository
	Storage         *Storage
	HTTP            *http.Client
	AdminID         string
	SystemKey       ed25519.PrivateKey
}

func id(prefix string) string {
	b := make([]byte, 12)
	rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
func body(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func authorityConfig(domain string) (string, string, string) {
	prefix := strings.ToUpper(domain)
	return os.Getenv(prefix + "_AUTH_URL"), os.Getenv(prefix + "_AUTH_TOKEN"), os.Getenv(prefix + "_AUTH_PUBLIC")
}
func (s *Service) authority(ctx context.Context, domain, path string, in, out any) error {
	base, token, _ := authorityConfig(domain)
	req, e := http.NewRequestWithContext(ctx, "POST", base+path, bytes.NewReader(body(in)))
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	r, e := s.HTTP.Do(req)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if e != nil {
		return e
	}
	if r.StatusCode != 200 {
		return fmt.Errorf("%s authority: HTTP %d %.160s", domain, r.StatusCode, b)
	}
	return json.Unmarshal(b, out)
}
func (s *Service) publicKeys(ctx context.Context, domain string, attrs []string) ([]secure.Public, error) {
	var out struct {
		Public []secure.Public `json:"public"`
	}
	e := s.authority(ctx, domain, "/public", map[string]any{"attributes": attrs}, &out)
	return out.Public, e
}
func (s *Service) ensureMember(st *State, uid string) (*Member, error) {
	m := st.Members[uid]
	if m != nil {
		return m, nil
	}
	name, e := pkg.GetUsername(uid)
	if e != nil {
		return nil, e
	}
	m = &Member{ID: uid, Name: name, Status: "unaffiliated", Admin: uid == s.AdminID}
	st.Members[uid] = m
	return m, nil
}
func (s *Service) syncIdentity(ctx context.Context, m *Member, st *State) error {
	if m.PublicKey == "" {
		return nil
	}
	org, msp, kind := m.Org, 1, "applicant"
	enabled := active(st, m)
	if o := st.Organizations[m.Org]; o != nil {
		msp = o.MSP
		kind = o.Kind
	}
	if m.Admin {
		org = "platform"
		msp = 1
		kind = "platform"
		enabled = true
	}
	if e := s.markRegistryExternal(ctx); e != nil {
		return e
	}
	_, e := pkg.WorkspaceInvoke(1, "RegisterWorkspaceIdentity", string(body(map[string]any{"id": m.ID, "org": org, "msp": fmt.Sprintf("Org%dMSP", msp), "kind": kind, "publicKey": m.PublicKey, "active": enabled, "memberStatus": m.Status})))
	return e
}
func (s *Service) Bootstrap(ctx context.Context) error {
	if e := s.Repo.Init(); e != nil {
		return e
	}
	if e := s.Repo.initIndexes(); e != nil {
		return e
	}
	if e := s.initJobs(); e != nil {
		return e
	}
	username, password := os.Getenv("BOOTSTRAP_ADMIN"), os.Getenv("BOOTSTRAP_PASSWORD")
	uid, e := pkg.GetUserID(username)
	existingAdmin := false
	if e == nil && len(password) < 16 {
		st, readErr := s.Repo.Read(ctx)
		if readErr != nil {
			return readErr
		}
		existingAdmin = st.Members[uid] != nil && st.Members[uid].Admin
	}
	if err := validateBootstrapCredentials(username, password, existingAdmin); err != nil {
		return err
	}
	if _, initErr := pkg.WorkspaceInvoke(1, "InitializeWorkspace"); initErr != nil {
		return initErr
	}
	if e != nil {
		uid = pkg.GenerateID()
		if e = pkg.InsertUser(&model.MysqlUser{UserID: uid, Username: username, Password: password, RealInfo: "platform-operator", Type: "平台管理员"}); e != nil {
			return e
		}
		if _, e = pkg.ChaincodeInvoke("RegisterUser", []string{uid, "平台管理员", "platform-operator"}); e != nil {
			return e
		}
	}
	s.AdminID = uid
	if e = pkg.Login(&model.MysqlUser{Username: username, Password: password}); e != nil {
		return errors.New("bootstrap username already exists with different credentials")
	}
	if _, e = pkg.ChaincodeQuery("GetUserType", uid); e != nil {
		if _, e = pkg.ChaincodeInvoke("RegisterUser", []string{uid, "平台管理员", "platform-operator"}); e != nil {
			return e
		}
	}
	dir := os.Getenv("RUNTIME_DIR")
	if dir == "" {
		dir = "runtime"
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	keyfile := filepath.Join(dir, "revocation-signing.key")
	key, e := os.ReadFile(keyfile)
	if os.IsNotExist(e) {
		_, priv, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return e
		}
		key = priv
		if e = os.WriteFile(keyfile, key, 0600); e != nil {
			return e
		}
	} else if e != nil {
		return e
	}
	if len(key) != ed25519.PrivateKeySize {
		return errors.New("invalid revocation signing key")
	}
	s.SystemKey = ed25519.PrivateKey(key)
	if _, e = pkg.WorkspaceInvoke(1, "RegisterWorkspaceIdentity", string(body(map[string]any{"id": "exception-service", "org": "platform", "msp": "Org1MSP", "kind": "exception", "publicKey": secure.B64(s.SystemKey.Public().(ed25519.PublicKey)), "active": true}))); e != nil {
		return e
	}
	if _, e = pkg.WorkspaceInvoke(1, "RegisterWorkspaceIdentity", string(body(map[string]any{"id": "revocation-service", "org": "platform", "msp": "Org1MSP", "kind": "revocation", "publicKey": secure.B64(s.SystemKey.Public().(ed25519.PublicKey)), "active": true}))); e != nil {
		return e
	}
	return s.Repo.With(ctx, func(st *State, tx *Unit) error {
		m, e := s.ensureMember(st, uid)
		if e != nil {
			return e
		}
		m.Admin = true
		m.Name = username
		var registryDone int
		if e = s.Repo.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM workspace_jobs WHERE id='bootstrap_registry_owner_v1' AND state='done'").Scan(&registryDone); e != nil {
			return e
		}
		if registryDone == 0 {
			for _, o := range st.Organizations {
				if o.Status == "approved" || o.Status == "suspended" || o.Status == "exited" {
					if _, e = pkg.WorkspaceInvoke(1, "RegisterWorkspaceOrganization", string(body(o))); e != nil {
						return e
					}
				}
			}
			if _, e = tx.Exec("INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES('bootstrap_registry_owner_v1',?,'bootstrap.registry','','','{}','done')", uid); e != nil {
				return e
			}
		}
		return nil
	})
}
func (s *Service) Enroll(ctx context.Context, uid, key string, wallet json.RawMessage) error {
	jobID := "enroll_" + secure.Digest(body([]string{uid, key}))[:48]
	if _, e := s.Repo.DB.ExecContext(ctx, "INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,?,'identity.enroll','','',?,'pending')", jobID, uid, string(body(map[string]any{"publicKey": key, "wallet": wallet}))); e != nil {
		return e
	}
	_, e := s.runJob(ctx, jobID, func(work context.Context) (any, error) {
		locked, release, e := s.operationLocks(work, uid, "identity.enroll", nil)
		if e != nil {
			return nil, e
		}
		defer release()
		return nil, s.enroll(locked, uid, key, wallet)
	})
	return e
}
func (s *Service) enroll(ctx context.Context, uid, key string, wallet json.RawMessage) error {
	b, e := secure.Bytes(key)
	if e != nil || len(b) != ed25519.PublicKeySize {
		return errors.New("invalid signing public key")
	}
	return s.Repo.With(ctx, func(st *State, tx *Unit) error {
		m, e := s.ensureMember(st, uid)
		if e != nil {
			return e
		}
		if m.PublicKey != "" && m.PublicKey != key {
			return errors.New("this account already has a signing key; use its original browser or key backup")
		}
		m.PublicKey = key
		if len(wallet) > 0 && len(wallet) < 8192 {
			m.Wallet = wallet
		}
		if e = s.syncIdentity(ctx, m, st); e != nil {
			return e
		}
		if op, ok := ctx.Value(operationKey{}).(string); ok {
			if _, e = tx.Exec("UPDATE workspace_jobs SET state='done' WHERE id=?", op); e != nil {
				return e
			}
		}
		return audit(tx, uid, "identity.enroll", uid, map[string]any{"publicKeyDigest": secure.Digest(b)})
	})
}

func (s *Service) manage(ctx context.Context, uid, action string, input json.RawMessage) (any, error) {
	locked, release, err := s.operationLocks(ctx, uid, action, input)
	if err != nil {
		return nil, err
	}
	defer release()
	ctx = locked
	var out any
	e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		m, e := s.ensureMember(st, uid)
		if e != nil {
			return e
		}
		var in struct {
			ID, Name, Kind, License, Org, User, Role, DocumentID, Reason, Resolution, ValidUntil, Scope, ExpiresAt string
			Min, Max                                                                                               float64
		}
		if e = json.Unmarshal(input, &in); e != nil {
			return e
		}
		switch action {
		case "document.cancel":
			d := st.Documents[in.ID]
			if d == nil || d.Owner != uid || (d.State != "reserved" && d.State != "stored") {
				return errors.New("own unpublished draft required")
			}
			for _, c := range st.Commands {
				if c.Actor != uid || (c.State != "prepared" && c.State != "executing") {
					continue
				}
				var event Event
				json.Unmarshal([]byte(c.Payload), &event)
				if event.Action != "anchor.publish" {
					continue
				}
				var selection struct{ Documents []string }
				json.Unmarshal(c.Input, &selection)
				for _, did := range selection.Documents {
					if did != d.ID {
						continue
					}
					if c.State == "executing" {
						return errors.New("wait for signed publication to finish before cancelling")
					}
					c.State = "failed"
					c.Error = "document draft cancelled"
				}
			}
			d.State = "cancelled"
			out = d
		case "organization.create":
			if m.Admin {
				return errors.New("use an enterprise account for business participation")
			}
			if m.Org != "" {
				return errors.New("already associated with an enterprise")
			}
			if len(strings.TrimSpace(in.Name)) < 2 || len(in.Name) > 100 || Kinds[in.Kind] == 0 || len(in.License) < 3 {
				return errors.New("enterprise name, type and credential required")
			}
			o := &Organization{ID: operationID(ctx, "org_"), Name: strings.TrimSpace(in.Name), Kind: in.Kind, Owner: uid, Status: "pending", License: in.License, MSP: Kinds[in.Kind], Created: now()}
			if in.ValidUntil == "" {
				in.ValidUntil = time.Now().In(time.FixedZone("CST", 8*3600)).AddDate(1, 0, 0).Format("2006-01-02")
			}
			expiry, e := time.Parse(time.RFC3339, in.ValidUntil+"T23:59:59+08:00")
			if e != nil || !time.Now().Before(expiry) {
				return errors.New("credential expiry must be a future calendar date")
			}
			o.ValidUntil = in.ValidUntil
			st.Organizations[o.ID] = o
			m.Org = o.ID
			m.Role = "manager"
			m.Status = "pending"
			out = o
		case "organization.approve":
			if !m.Admin {
				return errors.New("platform administrator required")
			}
			o := st.Organizations[in.ID]
			if o == nil || o.Status != "pending" {
				return errors.New("pending enterprise not found")
			}
			o.Status = "approved"
			if !organizationValid(o) {
				return errors.New("enterprise credential has expired")
			}
			if e = s.markRegistryExternal(ctx); e != nil {
				return e
			}
			if _, e = pkg.WorkspaceInvoke(1, "RegisterWorkspaceOrganization", string(body(o))); e != nil {
				return e
			}
			owner := st.Members[o.Owner]
			owner.Status = "active"
			if e = s.syncIdentity(ctx, owner, st); e != nil {
				return e
			}
			out = o
		case "organization.reject":
			if !m.Admin || len(strings.TrimSpace(in.Reason)) < 3 {
				return errors.New("platform reviewer and a specific rejection reason required")
			}
			o := st.Organizations[in.ID]
			if o == nil || o.Status != "pending" {
				return errors.New("pending enterprise required")
			}
			o.Status = "rejected"
			o.ReviewNote = in.Reason
			owner := st.Members[o.Owner]
			owner.Org = ""
			owner.Role = ""
			owner.Status = "unaffiliated"
			out = o
		case "organization.renew":
			if !m.Admin {
				return errors.New("platform reviewer required")
			}
			o := st.Organizations[in.ID]
			expiry, e := time.Parse(time.RFC3339, in.ValidUntil+"T23:59:59+08:00")
			if o == nil || (o.Status != "approved" && o.Status != "suspended") || e != nil || !time.Now().Before(expiry) || len(in.License) < 3 {
				return errors.New("approved enterprise, verified credential and future expiry required")
			}
			o.ValidUntil = in.ValidUntil
			o.License = in.License
			if e = s.markRegistryExternal(ctx); e != nil {
				return e
			}
			if _, e = pkg.WorkspaceInvoke(1, "RegisterWorkspaceOrganization", string(body(o))); e != nil {
				return e
			}
			out = o
		case "member.join":
			if m.Admin {
				return errors.New("use an enterprise account for business participation")
			}
			if m.Org != "" {
				return errors.New("already associated with an enterprise")
			}
			o := st.Organizations[in.Org]
			if !organizationValid(o) {
				return errors.New("approved enterprise required")
			}
			m.Org = o.ID
			m.Role = "member"
			m.Status = "pending"
			out = m
		case "member.approve":
			target := st.Members[in.User]
			if target == nil || !orgManager(st, m, target.Org) || target.Status != "pending" {
				return errors.New("enterprise manager and pending member required")
			}
			target.Status = "active"
			if e = s.syncIdentity(ctx, target, st); e != nil {
				return e
			}
			out = target
		case "member.reject":
			target := st.Members[in.User]
			if target == nil || target.Status != "pending" || !orgManager(st, m, target.Org) || len(strings.TrimSpace(in.Reason)) < 3 {
				return errors.New("enterprise manager, pending member and rejection reason required")
			}
			target.Org = ""
			target.Role = ""
			target.Status = "unaffiliated"
			if e = s.syncIdentity(ctx, target, st); e != nil {
				return e
			}
			out = target
		case "member.disable":
			target := st.Members[in.User]
			if target == nil || (!orgManager(st, m, target.Org) && !authorizedRevocation(ctx, uid, action, in.User, "")) || target.ID == uid || target.Admin {
				return errors.New("cannot disable this member")
			}
			target.Status = "disabled"
			target.Revision++
			if e = s.syncIdentity(ctx, target, st); e != nil {
				return e
			}
			for _, d := range st.Documents {
				if d.Grants[target.ID] {
					d.Grants[target.ID] = false
					if d.State == "anchored" {
						if e = s.rotateDocument(ctx, st, d, "member-disable:"+in.User+":"+d.ID); e != nil {
							return e
						}
					}
				}
			}
			for _, r := range st.Shares {
				if r.User == target.ID && (r.Status == "approved" || r.Status == "pending") {
					r.Status = "revoked"
				}
			}
			out = target
		case "share.request":
			d := st.Documents[in.DocumentID]
			if d == nil || !active(st, m) || !linked(st.Batches[d.BatchID], m.Org) || d.State != "anchored" || d.Owner == uid {
				return errors.New("an anchored document within your assigned batch is required")
			}
			if strings.TrimSpace(in.Reason) == "" {
				return errors.New("access reason required")
			}
			for _, r := range st.Shares {
				if r.DocumentID == d.ID && r.User == uid && grantLive(r) {
					return errors.New("an access request already exists")
				}
			}
			if in.Scope == "" {
				in.Scope = "read"
			}
			if in.Scope != "read" && in.Scope != "verify" {
				return errors.New("read or verify scope required")
			}
			if in.ExpiresAt == "" {
				in.ExpiresAt = time.Now().Add(7 * 24 * time.Hour).UTC().Format(time.RFC3339)
			}
			expiry, err := time.Parse(time.RFC3339, in.ExpiresAt)
			if err != nil || !time.Now().Before(expiry) || expiry.After(time.Now().Add(90*24*time.Hour)) {
				return errors.New("grant expiry must be within the next 90 days")
			}
			r := &Share{Scope: in.Scope, ExpiresAt: in.ExpiresAt, ID: operationID(ctx, "share_"), DocumentID: d.ID, User: uid, Reason: in.Reason, Status: "pending", Created: now()}
			st.Shares[r.ID] = r
			out = r
		case "share.approve", "share.reject", "share.revoke":
			r := st.Shares[in.ID]
			if r == nil {
				return errors.New("request not found")
			}
			d := st.Documents[r.DocumentID]
			preauthorized := action == "share.revoke" && authorizedRevocation(ctx, uid, action, r.User, r.DocumentID)
			if d == nil || (!active(st, m) && !m.Admin && !preauthorized) || (uid != d.Owner && !orgManager(st, m, d.Org) && !preauthorized) {
				return errors.New("document owner or enterprise manager required")
			}
			target := st.Members[r.User]
			if action == "share.approve" {
				if r.Status != "pending" || !grantLive(r) || !active(st, target) || !linked(st.Batches[d.BatchID], target.Org) {
					return errors.New("requester is no longer eligible")
				}
				r.Status = "approved"
				d.Grants[r.User] = true
			} else if action == "share.reject" {
				if r.Status != "pending" {
					return errors.New("pending request required")
				}
				r.Status = "rejected"
			} else {
				if r.Status != "approved" && !(preauthorized && r.Status == "revoked") {
					return errors.New("approved grant required")
				}
				r.Status = "revoked"
				d.Grants[r.User] = false
				if e = s.rotateDocument(ctx, st, d, r.ID+":revoke"); e != nil {
					return e
				}
			}
			out = r
		case "case.create":
			b := st.Batches[in.ID]
			if b == nil {
				return errors.New("batch not found")
			}
			if len(strings.TrimSpace(in.Reason)) < 3 {
				return errors.New("a specific reason is required")
			}
			typ := in.Kind
			if typ != "temperature" {
				typ = "complaint"
			}
			if typ == "temperature" {
				return errors.New("temperature exceptions are generated from anchored signed measurements")
			}
			c := &Case{ID: operationID(ctx, "case_"), BatchID: b.ID, Reporter: uid, Type: typ, Reason: in.Reason, Status: "open", Created: now(), DocumentID: in.DocumentID, Min: in.Min, Max: in.Max}
			st.Cases[c.ID] = c
			out = c
		case "case.resolve":
			return errors.New("signed case.review with anchored review report required")
		default:
			return errors.New("unknown management operation")
		}
		safeOut := out
		if member, ok := out.(*Member); ok {
			copy := *member
			copy.Wallet = nil
			safeOut = &copy
		}
		if op, ok := ctx.Value(operationKey{}).(string); ok {
			if _, e = tx.Exec("UPDATE workspace_jobs SET state='done',result=?,last_error='' WHERE id=?", string(body(out)), op); e != nil {
				return e
			}
		}
		return audit(tx, uid, action, in.ID, map[string]any{"input": in, "result": safeOut})
	})
	return out, e
}

func (s *Service) Reserve(ctx context.Context, uid string, input json.RawMessage) (any, error) {
	var out any
	e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		m, e := s.ensureMember(st, uid)
		if e != nil {
			return e
		}
		var in struct {
			BatchID, Name, Type, Previous, StorageBatch string
			Measurement                                 *Measurement
			CaseID                                      string
			Size                                        int
		}
		if e = json.Unmarshal(input, &in); e != nil {
			return e
		}
		b := st.Batches[in.BatchID]
		if !active(st, m) || !linked(b, m.Org) {
			return errors.New("assigned enterprise member required")
		}
		valid := map[string]bool{"planting_record": true, "inspection_report": true, "processing_record": true, "temperature_csv": true, "handover_record": true, "shipping_record": true, "sales_record": true, "allocation_statement": true, "review_report": true}
		if !valid[in.Type] || in.Size < 1 || in.Size > 32<<20 || len(in.Name) == 0 || len(in.Name) > 160 {
			return errors.New("valid document type, name and size (max 32 MiB) required")
		}
		if in.Type == "inspection_report" && st.Organizations[m.Org].Kind != "quality" {
			return errors.New("inspection reports must be issued by the assigned inspection organization")
		}
		kind := st.Organizations[m.Org].Kind
		if in.Type == "temperature_csv" {
			if b.Status != "in_transit" && !(b.Status == "frozen" && b.BeforeFreeze == "in_transit") {
				return errors.New("仅运输中或运输冻结的批次可登记温度记录")
			}
			if e = validateMeasurement(in.Measurement, uid); e != nil {
				return e
			}
		}
		if in.Type == "review_report" {
			c := st.Cases[in.CaseID]
			if c == nil || c.BatchID != b.ID || c.Status != "open" || kind != "quality" {
				return errors.New("复核报告须关联当前批次的待复核异常")
			}
		}
		if in.Type == "allocation_statement" && (b.Owner != m.Org || (kind != "farmer" && kind != "factory")) {
			return errors.New("期初台账须由来源批次所属企业签发")
		}
		if in.Type == "planting_record" && kind != "farmer" {
			return errors.New("planting records must be issued by the assigned producer")
		}
		if in.Type == "shipping_record" && kind != "logistics" || in.Type == "sales_record" && kind != "shop" {
			return errors.New("凭证类型与企业业务角色不一致")
		}
		if in.Type == "processing_record" && kind != "factory" || in.Type == "temperature_csv" && kind != "logistics" || in.Type == "handover_record" && kind != "logistics" && kind != "shop" {
			return errors.New("document type does not belong to your business role")
		}
		var group *Anchor
		if in.StorageBatch != "" {
			group = st.Anchors[in.StorageBatch]
			if group == nil || group.Owner != m.Org || group.Epoch != 0 || len(group.Documents) >= 100 {
				return errors.New("an unpublished storage batch from your enterprise is required")
			}
		} else {
			group = &Anchor{ID: id("anchor_"), Owner: m.Org, Documents: []string{}, Created: now()}
			st.Anchors[group.ID] = group
		}
		d := &Document{ID: id("doc_"), BatchID: b.ID, Owner: uid, Org: m.Org, Name: in.Name, Type: in.Type, Size: in.Size, Version: 1, Previous: in.Previous, State: "reserved", Grants: map[string]bool{uid: true}, Created: now()}
		d.AnchorID = group.ID
		if in.Type == "temperature_csv" {
			d.Measurement = in.Measurement
			d.ContextDigest = measurementDigest(in.Measurement)
		}
		if in.Type == "review_report" {
			d.CaseID = in.CaseID
			d.ContextDigest = secure.Digest(body([]string{"case", in.CaseID, b.ID}))
		}
		group.Documents = append(group.Documents, d.ID)
		if in.Previous != "" {
			old := st.Documents[in.Previous]
			if old == nil || old.Org != m.Org || old.BatchID != b.ID || old.Type != d.Type || old.State != "anchored" {
				return errors.New("previous document must belong to the same owner, batch and type")
			}
			d.Version = old.Version + 1
		}
		orgs := []string{}
		for _, o := range b.Participants {
			orgs = append(orgs, "enterprise:"+o+":member")
		}
		sort.Strings(orgs)
		pubs, e := s.publicKeys(ctx, "enterprise", orgs)
		if e != nil {
			return e
		}
		scope, e := s.publicKeys(ctx, "collaboration", []string{"collaboration:" + d.ID + ":read"})
		if e != nil {
			return e
		}
		attrs := []string{}
		bases := []string{}
		for _, p := range pubs {
			attrs = append(attrs, p.Attribute)
			bases = append(bases, p.Attribute[:strings.LastIndex(p.Attribute, ":v")])
		}
		d.Policy = "(" + strings.Join(attrs, " OR ") + ") AND " + scope[0].Attribute
		d.PolicyDigest = secure.Digest([]byte("(" + strings.Join(bases, " OR ") + ") AND collaboration:" + d.ID + ":read"))
		context := []string{d.ID, group.ID, b.ID, d.Type, d.PolicyDigest, fmt.Sprint(d.Size), fmt.Sprint(d.Version), d.Previous, d.Owner}
		if d.ContextDigest != "" {
			context = append(context, d.ContextDigest)
		}
		aad := body(context)
		d.AAD = secure.B64(aad)
		st.Documents[d.ID] = d
		out = map[string]any{"document": d, "public": append(pubs, scope...)}
		return audit(tx, uid, "document.reserve", d.ID, map[string]any{"batchId": b.ID, "type": d.Type, "version": d.Version})
	})
	return out, e
}
func (s *Service) Upload(ctx context.Context, uid string, input json.RawMessage) (any, error) {
	var in struct {
		ID             string           `json:"id"`
		Encrypted      secure.Encrypted `json:"encrypted"`
		OwnerSignature string           `json:"ownerSignature"`
	}
	if e := json.Unmarshal(input, &in); e != nil {
		return nil, e
	}
	var out any
	e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		d := st.Documents[in.ID]
		m := st.Members[uid]
		if d == nil || d.Owner != uid || d.State != "reserved" || !active(st, m) {
			return errors.New("reserved document owned by an active member required")
		}
		if in.Encrypted.Header.Policy != d.Policy {
			return errors.New("encapsulation policy differs from reservation")
		}
		if _, e := secure.Decode(in.Encrypted.Header); e != nil {
			return e
		}
		cipher, e := secure.Bytes(in.Encrypted.Cipher)
		if e != nil || len(cipher) != d.Size+16 {
			return errors.New("encrypted file length differs from reservation")
		}
		nonce, e := secure.Bytes(in.Encrypted.Nonce)
		if e != nil || len(nonce) != 12 {
			return errors.New("invalid AES-GCM nonce")
		}
		hash := secure.Digest(cipher)
		aad, _ := secure.Bytes(d.AAD)
		msg := "DOC|" + d.ID + "|" + hash + "|" + secure.Digest(aad) + "|" + d.PolicyDigest + "|" + in.Encrypted.Nonce
		pub, _ := secure.Bytes(m.PublicKey)
		sig, _ := secure.Bytes(in.OwnerSignature)
		if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, []byte(msg), sig) {
			return errors.New("invalid content-owner signature")
		}
		dataObject, e := packData(DataMetadata{"AES256GCM-v1", d.ID, in.Encrypted.Nonce, d.AAD, in.OwnerSignature}, cipher)
		if e != nil {
			return e
		}
		dataCID, e := s.Storage.Put(ctx, dataObject)
		if e != nil {
			return e
		}
		keyData := body(in.Encrypted.Header)
		keyCID, e := s.Storage.Put(ctx, keyData)
		if e != nil {
			return e
		}
		d.DataCID = dataCID
		d.KeyCID = keyCID
		d.DataHash = hash
		d.KeyHash = secure.Digest(keyData)
		d.Nonce = in.Encrypted.Nonce
		d.OwnerSignature = in.OwnerSignature
		d.State = "stored"
		d.Replicas = s.Storage.Replicas
		out = d
		return audit(tx, uid, "document.stored", d.ID, map[string]any{"dataCID": dataCID, "keyCID": keyCID, "minReplicas": d.Replicas})
	})
	return out, e
}
func (s *Service) buildAnchor(ctx context.Context, st *State, owner string, ids []string, anchorID string, epoch int) (*Anchor, *Manifest, error) {
	if len(ids) < 1 || len(ids) > 100 {
		return nil, nil, errors.New("select between 1 and 100 documents")
	}
	objects := []ManifestObject{}
	versions := []string{}
	seen := map[string]bool{}
	for _, did := range ids {
		d := st.Documents[did]
		if d == nil || d.Org != owner || d.AnchorID != anchorID || (d.State != "stored" && d.State != "anchored") || seen[did] {
			return nil, nil, errors.New("all documents must be stored, distinct and owned by the submitting enterprise")
		}
		seen[did] = true
		b, e := s.Storage.Get(ctx, d.KeyCID)
		if e != nil {
			return nil, nil, e
		}
		if secure.Digest(b) != d.KeyHash {
			return nil, nil, errors.New("key object digest mismatch")
		}
		var h secure.Header
		if e = json.Unmarshal(b, &h); e != nil {
			return nil, nil, e
		}
		attrs := []string{}
		for a := range h.Components {
			attrs = append(attrs, a)
		}
		sort.Strings(attrs)
		versionBytes := body(attrs)
		aad, _ := secure.Bytes(d.AAD)
		signature, _ := secure.Bytes(d.OwnerSignature)
		fields := []string{d.ID, d.BatchID, d.Type, d.DataCID, d.KeyCID, d.DataHash, d.KeyHash, string(versionBytes), secure.Digest(aad), d.PolicyDigest, fmt.Sprint(d.Version), d.Previous, d.AnchorID, d.Owner, secure.Digest(signature), d.Nonce}
		objects = append(objects, ManifestObject{ID: d.ID, Fields: fields, Header: h, OwnerSignature: d.OwnerSignature})
		versions = append(versions, d.ID+":"+string(versionBytes))
	}
	allFields := [][]string{}
	for _, object := range objects {
		allFields = append(allFields, object.Fields)
	}
	root, proofs, err := s.Storage.Aggregate(ctx, allFields)
	if err != nil {
		return nil, nil, err
	}
	for i := range objects {
		objects[i].Proof = proofs[i]
	}
	manifest := &Manifest{anchorID, epoch, objects, versions}
	cid, e := s.Storage.Put(ctx, body(manifest))
	if e != nil {
		return nil, nil, e
	}
	a := &Anchor{ID: anchorID, Root: root, ManifestCID: cid, VersionDigest: secure.Digest(body(versions)), Owner: owner, Epoch: epoch, Count: len(ids), Documents: ids, Created: now()}
	return a, manifest, nil
}
func (s *Service) Prepare(ctx context.Context, uid, action string, input json.RawMessage) (any, error) {
	var out any
	e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		m, e := s.ensureMember(st, uid)
		if e != nil {
			return e
		}
		if (!active(st, m) && !(m.Admin && (action == "batch.balance.open" || action == "identity.rotate" || action == "identity.recover.approve"))) || m.PublicKey == "" {
			return errors.New("approved enterprise membership and client signing key required")
		}
		var in struct {
			BatchID, Title, Origin, Unit, ReportID, Reason, DocumentID           string
			CaseID, Resolution, RequestID, PublicKey, NewSignature, WalletDigest string
			Wallet                                                               json.RawMessage
			LossQuantity, UsedQuantity                                           float64
			Inputs                                                               []BatchInput
			Participants                                                         map[string]string
			Parents, Documents                                                   []string
			Quantity, MinTemp, MaxTemp                                           float64
		}
		if e = json.Unmarshal(input, &in); e != nil {
			return e
		}
		ev := Event{ID: id("event_"), Action: action, Actor: uid, Org: m.Org, BatchID: in.BatchID, Time: now()}
		switch action {
		case "identity.rotate":
			digest, err := secure.WalletDigest(in.Wallet)
			if err != nil {
				return err
			}
			if !verifyNewKey(in.PublicKey, "ROTATE|"+uid+"|"+in.PublicKey+"|"+digest, in.NewSignature) {
				return errors.New("new-key proof required")
			}
			for _, d := range st.Documents {
				if d.Owner == uid && (d.State == "reserved" || d.State == "stored") {
					return errors.New("publish or cancel draft documents before key rotation")
				}
			}
			ev.Data = body(map[string]any{"publicKey": in.PublicKey, "newSignature": in.NewSignature, "walletDigest": digest})
			if m.Admin {
				ev.Org = "platform"
			}
		case "identity.recover.approve":
			r := st.Recoveries[in.RequestID]
			if r == nil || r.Status != "pending" || r.User == uid {
				return errors.New("independent reviewer and pending recovery required")
			}
			target := st.Members[r.User]
			if target == nil || (!m.Admin && (m.Org != target.Org || st.Organizations[target.Org].Owner != uid)) {
				return errors.New("enterprise owner or platform reviewer required")
			}
			ev.Data = body(map[string]any{"requestId": in.RequestID})
			if m.Admin {
				ev.Org = "platform"
			}
		case "case.review":
			c := st.Cases[in.CaseID]
			if c == nil || c.Status != "open" || len(strings.TrimSpace(in.Resolution)) < 3 {
				return errors.New("待复核异常与复核结论必填")
			}
			b := st.Batches[c.BatchID]
			if b == nil || b.Participants["quality"] != m.Org {
				return errors.New("仅指定质检机构可签署复核")
			}
			d := st.Documents[in.DocumentID]
			if d == nil || d.CaseID != c.ID {
				return errors.New("请选择绑定本次异常的复核报告")
			}
			evidence, e := selectEvidence(st, b.ID, m.Org, "review_report", d.ID)
			if e != nil {
				return e
			}
			ev.BatchID = b.ID
			ev.Revision = b.Revision
			ev.Data = body(map[string]any{"caseId": c.ID, "evidence": evidence, "aad": d.AAD, "resolutionDigest": secure.Digest([]byte(in.Resolution))})
		case "batch.balance.open":
			if !m.Admin || len(in.Reason) < 3 {
				return errors.New("平台核对人员和核对原因必填")
			}
			b := st.Batches[in.BatchID]
			if b == nil {
				return errors.New("批次不存在")
			}
			evidence, e := selectEvidence(st, b.ID, b.Owner, "allocation_statement", in.DocumentID)
			if e != nil {
				return e
			}
			ev.Org = "platform"
			ev.Data = body(map[string]any{"batchId": b.ID, "usedQuantity": in.UsedQuantity, "evidence": evidence, "reasonDigest": secure.Digest([]byte(in.Reason))})
		case "batch.create":
			kind := st.Organizations[m.Org].Kind
			if kind != "farmer" && kind != "factory" {
				return errors.New("producer enterprise required")
			}
			if len(in.Title) < 2 || len(in.Title) > 100 || in.Quantity <= 0 || math.IsNaN(in.Quantity) || math.IsInf(in.Quantity, 0) || len(in.Unit) == 0 || in.MinTemp > in.MaxTemp {
				return errors.New("product name, positive quantity, unit and valid temperature range required")
			}
			if len(in.Participants) != 5 {
				return errors.New("assign all five supply-chain participants")
			}
			for role, msp := range Kinds {
				o := st.Organizations[in.Participants[role]]
				if !organizationValid(o) || o.MSP != msp {
					return errors.New("each assigned enterprise must have its approved business type")
				}
			}
			if in.Participants[kind] != m.Org {
				return errors.New("creator must be the assigned producer")
			}
			if len(in.Parents) > 5 {
				return errors.New("at most five parent batches")
			}
			if kind == "factory" && len(in.Parents) == 0 {
				return errors.New("processing enterprise must reference a parent batch")
			}
			for _, p := range in.Parents {
				b := st.Batches[p]
				if b != nil {
					b = effectiveBatch(st, b)
				}
				if b == nil || !linked(b, m.Org) || b.Status == "recalled" || b.Status == "frozen" {
					return errors.New("parent batch is unrelated or unavailable")
				}
			}
			if e = validateInputs(st, in.Quantity, in.LossQuantity, in.Unit, in.Parents, in.Inputs); e != nil {
				return e
			}
			ev.BatchID = pkg.GenerateID()[1:]
			b := &Batch{ID: ev.BatchID, Title: in.Title, Owner: m.Org, Participants: in.Participants, Parents: in.Parents, Quantity: in.Quantity, Unit: in.Unit, Origin: in.Origin, MinTemp: in.MinTemp, MaxTemp: in.MaxTemp, Inputs: in.Inputs, LossQuantity: in.LossQuantity}
			ev.Data = body(b)
		case "anchor.publish":
			if len(in.Documents) == 0 {
				return errors.New("select stored documents first")
			}
			storageBatch := ""
			for _, did := range in.Documents {
				d := st.Documents[did]
				if d == nil || d.State != "stored" || d.Org != m.Org {
					return errors.New("unanchored stored documents from your enterprise required")
				}
				if storageBatch == "" {
					storageBatch = d.AnchorID
				}
				if storageBatch != d.AnchorID {
					return errors.New("publish each reserved storage batch separately")
				}
			}
			group := st.Anchors[storageBatch]
			if group == nil || group.Epoch != 0 {
				return errors.New("storage batch already published")
			}
			a, _, e := s.buildAnchor(ctx, st, m.Org, in.Documents, storageBatch, 1)
			if e != nil {
				return e
			}
			ev.Data = body(anchorPublic(a))
		default:
			b := st.Batches[in.BatchID]
			if b != nil {
				b = effectiveBatch(st, b)
			}
			if b == nil || !linked(b, m.Org) {
				return errors.New("assigned batch participant required")
			}
			if e = ValidateStage(b, st.Organizations[m.Org].Kind, m.Org, action); e != nil {
				return e
			}
			if action == "release" || action == "receive" || action == "sell" {
				for _, c := range st.Cases {
					if c.BatchID == b.ID && c.Type == "temperature" && c.Status == "open" {
						return errors.New("resolve cold-chain exceptions before releasing or transferring this batch")
					}
				}
			}
			ev.Revision = b.Revision
			data := map[string]any{"reasonDigest": secure.Digest([]byte(in.Reason))}
			if action == "release" {
				if !b.ReviewedAfterFreeze || b.LastReviewDocument == "" {
					return errors.New("本次冻结后须先签署关联已锚定报告的复核结论")
				}
				data["reviewDocumentId"] = b.LastReviewDocument
			}
			if typ := evidenceType(action); typ != "" {
				evidence, e := selectEvidence(st, b.ID, m.Org, typ, in.DocumentID)
				if e != nil {
					return e
				}
				data["evidence"] = evidence
			}
			if strings.HasPrefix(action, "inspect.") {
				d := st.Documents[in.ReportID]
				if d == nil || d.BatchID != b.ID || d.Org != m.Org || d.Type != "inspection_report" || d.State != "anchored" {
					return errors.New("anchored inspection report for this batch required")
				}
				if b.Status == "inspection_failed" && (d.Previous != b.LastReport || d.Version <= b.ReportVersion) {
					return errors.New("reinspection requires a newer report linked to the previous report")
				}
				data["reportAnchor"] = d.AnchorID
				data["reportFields"] = d.Fields
				data["reportProof"] = d.Proof
				data["reportOwnerSignature"] = d.OwnerSignature
			}
			if (action == "freeze" || action == "release" || action == "recall") && len(in.Reason) < 3 {
				return errors.New("specific review or disposition reason required")
			}
			ev.Data = body(data)
		}
		payload := string(body(ev))
		cmd := &Command{ID: ev.ID, Actor: uid, Payload: payload, State: "prepared", Input: input, Created: now()}
		st.Commands[cmd.ID] = cmd
		out = map[string]any{"commandId": cmd.ID, "payload": payload}
		return nil
	})
	return out, e
}
func (s *Service) Commit(ctx context.Context, uid, commandID, signature string) (any, error) {
	if e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		c := st.Commands[commandID]
		m := st.Members[uid]
		if c == nil || c.Actor != uid {
			return errors.New("command is not owned by an active member")
		}
		if c.State == "committed" {
			return nil
		}
		if !active(st, m) && !m.Admin {
			return errors.New("signer no longer eligible")
		}
		if c.State == "failed" {
			return errors.New(c.Error)
		}
		created, _ := time.Parse(time.RFC3339, c.Created)
		if c.State == "prepared" && time.Since(created) > 10*time.Minute {
			return errors.New("prepared command expired")
		}
		pub, _ := secure.Bytes(m.PublicKey)
		sig, _ := secure.Bytes(signature)
		if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, []byte(c.Payload), sig) {
			return errors.New("invalid command signature")
		}
		c.Signature = signature
		c.State = "executing"
		return nil
	}); e != nil {
		return nil, e
	}
	return s.execute(ctx, commandID)
}
func (s *Service) execute(ctx context.Context, commandID string) (any, error) {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	c := st.Commands[commandID]
	if c == nil {
		return nil, errors.New("command missing")
	}
	if c.State == "committed" {
		return c, nil
	}
	jobID := "command_" + commandID
	if _, e = s.Repo.DB.ExecContext(ctx, "INSERT IGNORE INTO workspace_jobs(id,actor,action,target_user,document_id,input,state) VALUES(?,?,'command.execute','','',?,'pending')", jobID, c.Actor, string(body(map[string]string{"commandId": commandID}))); e != nil {
		return nil, e
	}
	return s.runJob(ctx, jobID, func(work context.Context) (any, error) {
		var ev Event
		json.Unmarshal([]byte(c.Payload), &ev)
		keys := []string{}
		if m := st.Members[c.Actor]; m != nil {
			if m.Org != "" {
				keys = append(keys, "1org:"+m.Org)
			} else {
				keys = append(keys, "1identity:"+m.ID)
			}
		}
		if ev.BatchID != "" {
			keys = append(keys, "2batch:"+ev.BatchID)
		}
		if ev.Action == "anchor.publish" {
			var a Anchor
			json.Unmarshal(ev.Data, &a)
			keys = append(keys, "3anchor:"+a.ID)
		}
		if ev.Action == "identity.recover.approve" {
			var in struct{ RequestID string }
			json.Unmarshal(ev.Data, &in)
			if r := st.Recoveries[in.RequestID]; r != nil {
				if target := st.Members[r.User]; target != nil {
					keys = append(keys, "1org:"+target.Org)
				}
			}
		}
		locked, release, e := s.Repo.Lock(work, keys...)
		if e != nil {
			return nil, e
		}
		defer release()
		if fence := s.governanceFence(locked, keys); fence != nil {
			if _, receiptError := pkg.WorkspaceQuery("GetWorkspaceReceipt", commandID); receiptError != nil {
				return nil, fence
			}
		}
		return s.executeCommand(locked, commandID)
	})
}
func (s *Service) executeCommand(ctx context.Context, commandID string) (any, error) {
	var out any
	e := s.Repo.With(ctx, func(st *State, tx *Unit) error {
		c := st.Commands[commandID]
		if c == nil {
			return errors.New("command missing")
		}
		if c.State == "committed" {
			out = c
			return nil
		}
		if c.State != "executing" {
			return errors.New("command has not been signed")
		}
		m := st.Members[c.Actor]
		var ev Event
		if e := json.Unmarshal([]byte(c.Payload), &ev); e != nil {
			return e
		}
		txid, e := pkg.WorkspaceQuery("GetWorkspaceReceipt", c.ID)
		if e == nil {
			var decoded string
			if json.Unmarshal([]byte(txid), &decoded) == nil {
				txid = decoded
			}
		} else {
			if !strings.Contains(e.Error(), "record not found") {
				return e
			}
			if !active(st, m) && !m.Admin {
				return errors.New("signer no longer eligible")
			}
			if ev.Action == "anchor.publish" {
				var selection struct{ Documents []string }
				if e = json.Unmarshal(c.Input, &selection); e != nil {
					return e
				}
				for _, did := range selection.Documents {
					d := st.Documents[did]
					if d == nil || d.State != "stored" {
						return errors.New("selected document no longer publishable")
					}
				}
			}
			msp := 1
			if o := st.Organizations[m.Org]; o != nil {
				msp = o.MSP
			}
			txid, e = pkg.WorkspaceInvoke(msp, "RecordWorkspaceEvent", c.Payload, c.Signature)
			if e != nil {
				return e
			}
		}
		if ev.Action == "identity.rotate" {
			var in struct {
				PublicKey string
				Wallet    json.RawMessage
			}
			json.Unmarshal(c.Input, &in)
			m.PublicKey = in.PublicKey
			m.Wallet = in.Wallet
		} else if ev.Action == "identity.recover.approve" {
			var in struct{ RequestID string }
			json.Unmarshal(c.Input, &in)
			if e = s.projectRecovery(st, in.RequestID); e != nil {
				return e
			}
			if r := st.Recoveries[in.RequestID]; r != nil && r.Status == "approved" {
				if _, e = tx.Exec("UPDATE workspace_jobs SET state='done',last_error='' WHERE action='identity.recover.request' AND target_user=?", r.User); e != nil {
					return e
				}
			}
		} else if ev.Action == "anchor.publish" {
			var a Anchor
			if e = json.Unmarshal(ev.Data, &a); e != nil {
				return e
			}
			a.TxID = txid
			var original struct {
				Documents []string `json:"documents"`
			}
			if e = json.Unmarshal(c.Input, &original); e != nil {
				return e
			}
			a.Documents = original.Documents
			a.Created = ev.Time
			selected := map[string]bool{}
			for _, did := range a.Documents {
				selected[did] = true
			}
			for _, d := range st.Documents {
				if d.AnchorID == a.ID && !selected[d.ID] && (d.State == "reserved" || d.State == "stored") {
					d.State = "cancelled"
				}
			}
			st.Anchors[a.ID] = &a
			if e = s.projectAnchor(ctx, st, &a); e != nil {
				return e
			}
			if e = s.queueTemperatureAlerts(st, tx, a.Documents); e != nil {
				return e
			}
		} else {
			b := st.Batches[ev.BatchID]
			if b == nil {
				b = &Batch{}
				if e = json.Unmarshal(ev.Data, b); e != nil {
					return e
				}
				st.Batches[b.ID] = b
			}
			raw, e := pkg.WorkspaceQuery("GetWorkspaceBatch", ev.BatchID)
			if e != nil {
				return e
			}
			if e = json.Unmarshal([]byte(raw), b); e != nil {
				return e
			}
			if ev.Action == "batch.create" {
				for _, pid := range b.Parents {
					raw, e := pkg.WorkspaceQuery("GetWorkspaceBatch", pid)
					if e != nil {
						return e
					}
					if parent := st.Batches[pid]; parent != nil {
						if e = json.Unmarshal([]byte(raw), parent); e != nil {
							return e
						}
					}
				}
			}
		}
		c.State = "committed"
		if ev.Action == "freeze" {
			var input struct{ Reason string }
			json.Unmarshal(c.Input, &input)
			caseID := "case_freeze_" + ev.ID
			if st.Cases[caseID] == nil {
				st.Cases[caseID] = &Case{ID: caseID, BatchID: ev.BatchID, Reporter: c.Actor, Type: "freeze", Reason: input.Reason, Status: "open", Created: ev.Time}
			}
		}
		if ev.Action == "case.review" {
			var data struct {
				CaseID string `json:"caseId"`
			}
			var input struct{ Resolution, DocumentID string }
			json.Unmarshal(ev.Data, &data)
			json.Unmarshal(c.Input, &input)
			if item := st.Cases[data.CaseID]; item != nil {
				item.Status = "resolved"
				item.Resolution = input.Resolution
				item.ReviewDocumentID = input.DocumentID
				item.ReviewTxID = txid
			}
		}
		c.TxID = txid
		c.Error = ""
		if _, e = tx.Exec("UPDATE workspace_jobs SET state='done',result=?,last_error='' WHERE id=?", string(body(c)), "command_"+commandID); e != nil {
			return e
		}
		out = c
		detail := map[string]any{"eventId": c.ID, "txId": txid, "payloadBytes": len([]byte(c.Payload))}
		if ev.Action == "anchor.publish" {
			var a Anchor
			json.Unmarshal(ev.Data, &a)
			detail["anchorCount"] = a.Count
		}
		return audit(tx, c.Actor, ev.Action, ev.BatchID, detail)
	})
	if e != nil {
		_ = s.Repo.With(context.Background(), func(st *State, tx *Unit) error {
			if c := st.Commands[commandID]; c != nil {
				c.Error = e.Error()
				for _, terminal := range []string{"separate sale action retired", "selected document no longer publishable", "signer no longer eligible", "batch has changed", "current role or batch state", "assigned inspection organization", "newer report linked", "expired enterprise", "enterprise credential is not currently valid", "does not match business signer", "affected by upstream recall"} {
					if strings.Contains(e.Error(), terminal) || terminalAllocationError(e.Error()) {
						c.State = "failed"
						break
					}
				}
			}
			return nil
		})
	}
	if e == nil {
		go s.recoverExceptions(context.Background())
	}
	return out, e
}
func (s *Service) projectAnchor(ctx context.Context, st *State, a *Anchor) error {
	b, e := s.Storage.Get(ctx, a.ManifestCID)
	if e != nil {
		return e
	}
	var man Manifest
	if e = json.Unmarshal(b, &man); e != nil {
		return e
	}
	if man.ID != a.ID || man.Epoch != a.Epoch || len(man.Objects) != a.Count || len(man.Versions) != a.Count || secure.Digest(body(man.Versions)) != a.VersionDigest {
		return errors.New("manifest version digest mismatch")
	}
	ids := []string{}
	seen := map[string]bool{}
	for i, obj := range man.Objects {
		d := st.Documents[obj.ID]
		f := obj.Fields
		if d == nil || len(f) != 16 || seen[obj.ID] || d.Org != a.Owner || d.AnchorID != a.ID || !VerifyLeaf(f, obj.Proof, a.Root) {
			return errors.New("invalid anchored manifest object")
		}
		seen[obj.ID] = true
		ids = append(ids, obj.ID)
		aad, _ := secure.Bytes(d.AAD)
		signature, _ := secure.Bytes(d.OwnerSignature)
		for position, expected := range map[int]string{0: d.ID, 1: d.BatchID, 2: d.Type, 3: d.DataCID, 5: d.DataHash, 8: secure.Digest(aad), 9: d.PolicyDigest, 10: fmt.Sprint(d.Version), 11: d.Previous, 12: a.ID, 13: d.Owner, 14: secure.Digest(signature), 15: d.Nonce} {
			if f[position] != expected {
				return errors.New("manifest attempted to change immutable object context")
			}
		}
		attrs := []string{}
		if obj.OwnerSignature != d.OwnerSignature {
			return errors.New("content owner signature mismatch")
		}
		for attr := range obj.Header.Components {
			attrs = append(attrs, attr)
		}
		sort.Strings(attrs)
		if string(body(attrs)) != f[7] || man.Versions[i] != obj.ID+":"+f[7] || secure.Digest(body(obj.Header)) != f[6] || !cidPattern.MatchString(f[4]) || secure.Digest([]byte(versionSuffix.ReplaceAllString(obj.Header.Policy, ""))) != d.PolicyDigest {
			return errors.New("encapsulation or attribute version binding mismatch")
		}
		if _, e = secure.Decode(obj.Header); e != nil {
			return e
		}
		d.KeyCID = f[4]
		d.KeyHash = f[6]
		d.Policy = obj.Header.Policy
		d.AnchorID = a.ID
		d.Fields = obj.Fields
		d.Proof = obj.Proof
		d.State = "anchored"
	}
	if len(a.Documents) > 0 && !bytes.Equal(body(a.Documents), body(ids)) {
		return errors.New("manifest object set differs from the published selection")
	}
	a.Documents = ids
	return nil
}

var versionSuffix = regexp.MustCompile(`:v[0-9]+`)

func (s *Service) syncAnchor(ctx context.Context, st *State, id string) error {
	local := st.Anchors[id]
	if local == nil {
		return errors.New("anchor missing")
	}
	raw, e := pkg.WorkspaceQuery("GetWorkspaceAnchor", id)
	if e != nil {
		return e
	}
	var current Anchor
	if e = json.Unmarshal([]byte(raw), &current); e != nil {
		return e
	}
	if current.Epoch < local.Epoch {
		return errors.New("ledger peer is behind the local anchor; retry")
	}
	if current.Epoch == local.Epoch {
		if current.Root != local.Root {
			return errors.New("anchor root mismatch")
		}
		return nil
	}
	current.Created = local.Created
	if e = s.projectAnchor(ctx, st, &current); e != nil {
		return e
	}
	st.Anchors[id] = &current
	return nil
}

func (s *Service) rotateDocument(ctx context.Context, st *State, d *Document, operation string) error {
	locked, release, lockErr := s.Repo.Lock(ctx, "3anchor:"+d.AnchorID)
	if lockErr != nil {
		return lockErr
	}
	defer release()
	ctx = locked
	if e := s.syncAnchor(ctx, st, d.AnchorID); e != nil {
		return e
	}
	var rotation map[string]string
	if e := s.authority(ctx, "collaboration", "/rotate", map[string]any{"base": "collaboration:" + d.ID + ":read", "operation": operation}, &rotation); e != nil {
		return e
	}
	raw, e := s.Storage.Get(ctx, d.KeyCID)
	if e != nil {
		return e
	}
	var h secure.Header
	if e = json.Unmarshal(raw, &h); e != nil {
		return e
	}
	base := "collaboration:" + d.ID + ":read:v"
	currentAttr := ""
	currentVersion := 0
	for attr := range h.Components {
		if strings.HasPrefix(attr, base) {
			currentAttr = attr
			currentVersion, _ = strconv.Atoi(strings.TrimPrefix(attr, base))
			break
		}
	}
	needed, e := strconv.Atoi(strings.TrimPrefix(rotation["new"], base))
	if e != nil || needed <= 0 || currentVersion <= 0 {
		return errors.New("invalid attribute update version")
	}
	if currentVersion >= needed {
		return nil
	}
	latest, e := s.publicKeys(ctx, "collaboration", []string{"collaboration:" + d.ID + ":read"})
	if e != nil {
		return e
	}
	target := latest[0].Attribute
	component, ok := h.Components[currentAttr]
	if ok {
		var token secure.UpdateToken
		if e = s.authority(ctx, "collaboration", "/token", map[string]any{"old": currentAttr, "new": target, "component": component}, &token); e != nil {
			return e
		}
		h, e = s.Storage.Update(ctx, h, token)
		if e != nil {
			return e
		}
		keyData := body(h)
		cid, e := s.Storage.Put(ctx, keyData)
		if e != nil {
			return e
		}
		d.KeyCID = cid
		d.KeyHash = secure.Digest(keyData)
		d.Policy = h.Policy
	}
	old := st.Anchors[d.AnchorID]
	if old == nil {
		return errors.New("current anchor missing")
	}
	a, _, e := s.buildAnchor(ctx, st, old.Owner, old.Documents, old.ID, old.Epoch+1)
	if e != nil {
		return e
	}
	ev := Event{ID: "revoke_" + secure.Digest([]byte(operation))[:32], Action: "anchor.update", Actor: "revocation-service", Org: "platform", Time: rotation["created"], Data: body(anchorPublic(a))}
	payload := string(body(ev))
	signature := secure.B64(ed25519.Sign(s.SystemKey, []byte(payload)))
	txid, e := pkg.WorkspaceInvoke(1, "RecordWorkspaceEvent", payload, signature)
	if e != nil {
		return e
	}
	a.TxID = txid
	st.Anchors[a.ID] = a
	return s.projectAnchor(ctx, st, a)
}
func (s *Service) Tickets(ctx context.Context, uid, docID string) (any, error) {
	if s.revocationPending(ctx, uid, docID) {
		return nil, errors.New("revocation is being synchronized; access is blocked")
	}
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	m := st.Members[uid]
	d := st.Documents[docID]
	if !active(st, m) || d == nil || d.State != "anchored" || accessScope(st, d, uid) != "read" || !linked(st.Batches[d.BatchID], m.Org) {
		return nil, errors.New("current document grant and approved enterprise membership required")
	}
	ent, e := s.publicKeys(ctx, "enterprise", []string{"enterprise:" + m.Org + ":member"})
	if e != nil {
		return nil, e
	}
	scope, e := s.publicKeys(ctx, "collaboration", []string{"collaboration:" + d.ID + ":read"})
	if e != nil {
		return nil, e
	}
	out := []map[string]any{}
	for _, p := range append(ent, scope...) {
		domain := strings.Split(p.Attribute, ":")[0]
		_, token, public := authorityConfig(domain)
		claims := body(map[string]any{"gid": uid, "attributes": []string{p.Attribute}, "expires": accessExpiry(st, d, uid).Unix()})
		mac := hmac.New(sha256.New, []byte(token))
		mac.Write(claims)
		out = append(out, map[string]any{"url": public + "/issue", "claims": secure.B64(claims), "signature": hex.EncodeToString(mac.Sum(nil))})
	}
	if e = s.accessAudit(ctx, uid, "access.ticket", docID, map[string]any{"authorityCount": len(out)}); e != nil {
		return nil, e
	}
	return out, nil
}

func (s *Service) Bundle(ctx context.Context, uid, docID string) (any, error) {
	if s.revocationPending(ctx, uid, docID) {
		return nil, errors.New("revocation is being synchronized; access is blocked")
	}
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	d := st.Documents[docID]
	m := st.Members[uid]
	if d == nil || !active(st, m) || accessScope(st, d, uid) == "" || !linked(st.Batches[d.BatchID], m.Org) || d.State != "anchored" {
		return nil, errors.New("document access is not authorized")
	}
	a := st.Anchors[d.AnchorID]
	raw, e := pkg.WorkspaceQuery("GetWorkspaceAnchor", a.ID)
	if e != nil {
		return nil, e
	}
	var ledger Anchor
	if e = json.Unmarshal([]byte(raw), &ledger); e != nil {
		return nil, e
	}
	if ledger.Root != a.Root || ledger.Epoch != a.Epoch || ledger.ManifestCID != a.ManifestCID {
		return nil, errors.New("local metadata differs from current ledger anchor")
	}
	dataObject, e := s.Storage.Get(ctx, d.DataCID)
	if e != nil {
		return nil, e
	}
	meta, data, e := unpackData(dataObject)
	if e != nil {
		return nil, e
	}
	if meta.OID != d.ID || meta.AAD != d.AAD || meta.Nonce != d.Nonce || meta.OwnerSignature != d.OwnerSignature {
		return nil, errors.New("IPFS decryption metadata differs from anchored object context")
	}
	key, e := s.Storage.Get(ctx, d.KeyCID)
	if e != nil {
		return nil, e
	}
	if secure.Digest(data) != d.DataHash || secure.Digest(key) != d.KeyHash || !VerifyLeaf(d.Fields, d.Proof, ledger.Root) {
		return nil, errors.New("ciphertext integrity verification failed")
	}
	var h secure.Header
	if e = json.Unmarshal(key, &h); e != nil {
		return nil, e
	}
	ownerRaw, e := pkg.WorkspaceQuery("GetWorkspaceIdentity", d.Owner)
	if e != nil {
		return nil, e
	}
	var owner secure.SigningIdentity
	if e = json.Unmarshal([]byte(ownerRaw), &owner); e != nil {
		return nil, e
	}
	ownerKey, e := secure.SigningKeyAt(owner, ledger.OriginalAt, "DOC|"+d.ID+"|"+d.DataHash+"|"+d.Fields[8]+"|"+d.PolicyDigest+"|"+d.Nonce, d.OwnerSignature)
	if e != nil {
		return nil, e
	}
	if e = s.accessAudit(ctx, uid, "access.bundle", docID, map[string]any{"epoch": ledger.Epoch, "cipherBytes": len(data)}); e != nil {
		return nil, e
	}
	return map[string]any{"document": d, "anchor": ledger, "encrypted": secure.Encrypted{Cipher: secure.B64(data), Nonce: d.Nonce, Header: h}, "keyBytes": secure.B64(key), "ownerPublicKey": ownerKey, "accessScope": accessScope(st, d, uid)}, nil
}

func (s *Service) View(ctx context.Context, uid string) (any, error) {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return nil, e
	}
	if st.Members[uid] == nil {
		if e = s.Repo.With(ctx, func(state *State, tx *Unit) error { _, err := s.ensureMember(state, uid); return err }); e != nil {
			return nil, e
		}
		st, e = s.Repo.Read(ctx)
		if e != nil {
			return nil, e
		}
	}
	m := st.Members[uid]
	orgs := []*Organization{}
	for _, o := range st.Organizations {
		copy := *o
		if !m.Admin && m.Org != o.ID && o.Owner != uid {
			copy.License = ""
			copy.ReviewNote = ""
		}
		orgs = append(orgs, &copy)
	}
	members := []*Member{}
	for _, v := range st.Members {
		if m.Admin || v.ID == uid || active(st, m) && v.Org == m.Org && m.Org != "" {
			copy := *v
			copy.Wallet = nil
			members = append(members, &copy)
		}
	}
	batches := []*Batch{}
	docs := []*Document{}
	shares := []*Share{}
	cases := []*Case{}
	anchors := []*Anchor{}
	commands := []map[string]any{}
	for _, b := range st.Batches {
		if m.Admin || active(st, m) && linked(b, m.Org) {
			batches = append(batches, localAccounting(st, effectiveBatch(st, b)))
		}
	}
	for _, d := range st.Documents {
		if m.Admin || active(st, m) && linked(st.Batches[d.BatchID], m.Org) {
			copy := *d
			copy.AccessScope = accessScope(st, d, uid)
			copy.Grants = map[string]bool{uid: copy.AccessScope != ""}
			docs = append(docs, &copy)
		}
	}
	for _, r := range st.Shares {
		d := st.Documents[r.DocumentID]
		if m.Admin || r.User == uid || d != nil && (d.Owner == uid || orgManager(st, m, d.Org)) {
			copy := *r
			if requester := st.Members[r.User]; requester != nil {
				copy.RequesterName = requester.Name
				if org := st.Organizations[requester.Org]; org != nil {
					copy.RequesterOrgName = org.Name
				}
			}
			shares = append(shares, &copy)
		}
	}
	for _, c := range st.Cases {
		if m.Admin || c.Reporter == uid || active(st, m) && linked(st.Batches[c.BatchID], m.Org) {
			cases = append(cases, c)
		}
	}
	for _, a := range st.Anchors {
		if m.Admin || a.Owner == m.Org {
			anchors = append(anchors, a)
		}
	}
	for _, c := range st.Commands {
		if c.Actor == uid {
			commands = append(commands, map[string]any{"id": c.ID, "state": c.State, "error": c.Error, "txId": c.TxID, "created": c.Created})
		}
	}
	sort.Slice(orgs, func(i, j int) bool { return orgs[i].ID < orgs[j].ID })
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	sort.Slice(batches, func(i, j int) bool { return batches[i].ID > batches[j].ID })
	sort.Slice(docs, func(i, j int) bool {
		if docs[i].Created == docs[j].Created {
			return docs[i].ID > docs[j].ID
		}
		return docs[i].Created > docs[j].Created
	})
	sort.Slice(shares, func(i, j int) bool {
		if shares[i].Created == shares[j].Created {
			return shares[i].ID > shares[j].ID
		}
		return shares[i].Created > shares[j].Created
	})
	sort.Slice(cases, func(i, j int) bool {
		if cases[i].Created == cases[j].Created {
			return cases[i].ID > cases[j].ID
		}
		return cases[i].Created > cases[j].Created
	})
	return map[string]any{"me": m, "eligible": active(st, m), "organizations": orgs, "members": members, "batches": batches, "documents": docs, "shares": shares, "cases": cases, "anchors": anchors, "commands": commands, "recoveries": visibleRecoveries(st, m), "cryptoSuite": secure.Suite}, nil
}
func (s *Service) Public(ctx context.Context, batchID string) (any, error) {
	raw, e := pkg.WorkspaceQuery("GetWorkspaceBatch", batchID)
	if e != nil {
		return nil, e
	}
	var out Batch
	if e = json.Unmarshal([]byte(raw), &out); e != nil {
		return nil, e
	}
	return &out, nil
}

// Each category has one bounded dispatcher; stalled storage cannot starve alerts.
func (s *Service) launchRecovery(ctx context.Context, name string, fn func(context.Context)) {
	if _, running := s.RecoveryRunning.LoadOrStore(name, true); running {
		return
	}
	go func() {
		defer s.RecoveryRunning.Delete(name)
		work, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		fn(work)
	}()
}
func (s *Service) recoverCommands(ctx context.Context) {
	st, e := s.Repo.Read(ctx)
	if e != nil {
		return
	}
	slots := make(chan struct{}, 4)
	var done sync.WaitGroup
	count := 0
	for _, c := range st.Commands {
		if c.State != "executing" {
			continue
		}
		if count >= 20 {
			break
		}
		count++
		slots <- struct{}{}
		done.Add(1)
		go func(id string) {
			defer done.Done()
			defer func() { <-slots }()
			retry, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			_, _ = s.execute(retry, id)
		}(c.ID)
	}
	done.Wait()
}
func (s *Service) RunRecovery(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		s.launchRecovery(ctx, "management", s.recoverGeneric)
		s.launchRecovery(ctx, "expiry", s.expireShares)
		s.launchRecovery(ctx, "governance", s.recoverManagement)
		s.launchRecovery(ctx, "identity", s.recoverIdentities)
		s.launchRecovery(ctx, "revocation", s.recoverRevocations)
		s.launchRecovery(ctx, "temperature", s.recoverExceptions)
		s.launchRecovery(ctx, "commands", s.recoverCommands)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
