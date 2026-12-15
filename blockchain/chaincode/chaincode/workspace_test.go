package chaincode

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/hyperledger/fabric-chaincode-go/shimtest"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"testing"
)

type testIdentity struct{ id, msp string }

func (i testIdentity) GetID() (string, error)                         { return i.id, nil }
func (i testIdentity) GetMSPID() (string, error)                      { return i.msp, nil }
func (i testIdentity) GetAttributeValue(string) (string, bool, error) { return "", false, nil }
func (i testIdentity) AssertAttributeValue(string, string) error      { return nil }
func (i testIdentity) GetX509Certificate() (*x509.Certificate, error) { return nil, nil }
func TestWorkspaceIdentitySignaturesAndMSP(t *testing.T) {
	cc, e := contractapi.NewChaincode(&SmartContract{})
	if e != nil {
		t.Fatal("contract metadata:", e)
	}
	stub := shimtest.NewMockStub("trace", cc)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	ctx.SetClientIdentity(testIdentity{"operator", "Org1MSP"})
	s := new(SmartContract)
	stub.MockTransactionStart("init")
	defer stub.MockTransactionEnd("init")
	if e = s.InitializeWorkspace(ctx); e != nil {
		t.Fatal(e)
	}
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	raw, _ := json.Marshal(WorkspaceIdentity{ID: "farmer", Org: "F", MSP: "Org1MSP", Kind: "farmer", PublicKey: base64.StdEncoding.EncodeToString(pub), Active: true})
	if e = s.RegisterWorkspaceIdentity(ctx, string(raw)); e != nil {
		t.Fatal(e)
	}
	for role, org := range map[string]string{"farmer": "F", "quality": "Q", "factory": "P", "logistics": "L", "shop": "S"} {
		raw, _ = json.Marshal(map[string]string{"id": org, "kind": role, "status": "approved"})
		if e = s.RegisterWorkspaceOrganization(ctx, string(raw)); e != nil {
			t.Fatal(e)
		}
	}
	b := WorkspaceBatch{ID: "batch", Title: "test apples", Owner: "F", Quantity: 100, Unit: "kg", Participants: map[string]string{"farmer": "F", "quality": "Q", "factory": "P", "logistics": "L", "shop": "S"}}
	data, _ := json.Marshal(b)
	ev := WorkspaceEvent{ID: "create", Actor: "farmer", Org: "F", Action: "batch.create", BatchID: "batch", Data: data}
	payload, _ := json.Marshal(ev)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload))
	ctx.SetClientIdentity(testIdentity{"factory-peer", "Org3MSP"})
	if _, e = s.RecordWorkspaceEvent(ctx, string(payload), sig); e == nil {
		t.Fatal("cross-MSP submission accepted")
	}
	ctx.SetClientIdentity(testIdentity{"farmer-peer", "Org1MSP"})
	if _, e = s.RecordWorkspaceEvent(ctx, string(payload), base64.StdEncoding.EncodeToString(make([]byte, 64))); e == nil {
		t.Fatal("forged signature accepted")
	}
	if _, e = s.RecordWorkspaceEvent(ctx, string(payload), sig); e != nil {
		t.Fatal(e)
	}
	if _, e = s.RecordWorkspaceEvent(ctx, string(payload), sig); e != nil {
		t.Fatal("idempotent retry failed", e)
	}
	ev.ID = "process"
	ev.Action = "process"
	ev.Revision = 1
	ev.Data = json.RawMessage(`{}`)
	payload, _ = json.Marshal(ev)
	sig = base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload))
	if _, e = s.RecordWorkspaceEvent(ctx, string(payload), sig); e == nil {
		t.Fatal("producer bypassed processing role and inspection")
	}
}

func TestInspectionVersionsHandoverAndFreeze(t *testing.T) {
	cc, e := contractapi.NewChaincode(&SmartContract{})
	if e != nil {
		t.Fatal(e)
	}
	stub := shimtest.NewMockStub("trace", cc)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	ctx.SetClientIdentity(testIdentity{"operator", "Org1MSP"})
	stub.MockTransactionStart("workflow")
	defer stub.MockTransactionEnd("workflow")
	s := new(SmartContract)
	if e = s.InitializeWorkspace(ctx); e != nil {
		t.Fatal(e)
	}
	keys := map[string]ed25519.PrivateKey{}
	orgs := map[string]string{"farmer": "F", "quality": "Q", "factory": "P", "logistics": "L", "shop": "S"}
	msps := map[string]string{"farmer": "Org1MSP", "quality": "Org2MSP", "factory": "Org3MSP", "logistics": "Org4MSP", "shop": "Org5MSP"}
	for kind, org := range orgs {
		pub, key, _ := ed25519.GenerateKey(rand.Reader)
		keys[kind] = key
		raw, _ := json.Marshal(map[string]string{"id": org, "kind": kind, "status": "approved"})
		if e = s.RegisterWorkspaceOrganization(ctx, string(raw)); e != nil {
			t.Fatal(e)
		}
		raw, _ = json.Marshal(WorkspaceIdentity{ID: kind, Org: org, MSP: msps[kind], Kind: kind, PublicKey: base64.StdEncoding.EncodeToString(pub), Active: true})
		if e = s.RegisterWorkspaceIdentity(ctx, string(raw)); e != nil {
			t.Fatal(e)
		}
	}
	counter := 0
	invoke := func(kind, action string, revision int, data interface{}) error {
		counter++
		raw, _ := json.Marshal(data)
		ev := WorkspaceEvent{ID: fmt.Sprint("step", counter), Action: action, Actor: kind, Org: orgs[kind], BatchID: "B", Revision: revision, Data: raw}
		payload, _ := json.Marshal(ev)
		signature := base64.StdEncoding.EncodeToString(ed25519.Sign(keys[kind], payload))
		ctx.SetClientIdentity(testIdentity{kind, msps[kind]})
		_, e := s.RecordWorkspaceEvent(ctx, string(payload), signature)
		return e
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(invoke("farmer", "batch.create", 0, WorkspaceBatch{ID: "B", Title: "apples", Owner: "F", Participants: orgs, Quantity: 100, Unit: "kg"}))
	signatures := map[string]string{}
	report := func(id, previous string, version int) ([]string, string) {
		anchorID := "anchor-" + id
		nonce := "AAAAAAAAAAAAAAAA"
		sig := ed25519.Sign(keys["quality"], []byte("DOC|"+id+"|datahash|aadhash|policyhash|"+nonce))
		signatures[id] = base64.StdEncoding.EncodeToString(sig)
		fields := []string{id, "B", "inspection_report", "bafy-data", "bafy-key", "datahash", "keyhash", "versions", "aadhash", "policyhash", fmt.Sprint(version), previous, anchorID, "quality", wsHash(sig), nonce}
		raw, _ := json.Marshal(fields)
		root := wsHash(append([]byte("leaf:"), raw...))
		must(invoke("quality", "anchor.publish", 0, WorkspaceAnchor{ID: anchorID, Owner: "Q", Root: root, ManifestCID: "bafy-test-manifest-" + id, VersionDigest: wsHash([]byte("v1")), Count: 1, Epoch: 1}))
		return fields, anchorID
	}
	fields, a := report("report1", "", 1)
	data := map[string]interface{}{"reportAnchor": a, "reportFields": fields, "reportProof": []WorkspaceProof{}, "reportOwnerSignature": base64.StdEncoding.EncodeToString(make([]byte, 64))}
	if e = invoke("quality", "inspect.fail", 1, data); e == nil {
		t.Fatal("forged report owner signature accepted")
	}
	data["reportOwnerSignature"] = signatures["report1"]
	must(invoke("quality", "inspect.fail", 1, data))
	if e = invoke("factory", "process", 2, map[string]string{}); e == nil {
		t.Fatal("failed inspection bypassed")
	}
	if e = invoke("quality", "inspect.repass", 2, data); e == nil {
		t.Fatal("old report reused for reinspection")
	}
	fields, a = report("report2", "report1", 2)
	data = map[string]interface{}{"reportAnchor": a, "reportFields": fields, "reportProof": []WorkspaceProof{}, "reportOwnerSignature": signatures["report2"]}
	must(invoke("quality", "inspect.repass", 2, data))
	evidence := func(kind, typ, id string) map[string]interface{} {
		anchorID := "evidence-" + id
		nonce := "AAAAAAAAAAAAAAAA"
		aadHash := "aadhash"
		aad := ""
		if typ == "review_report" {
			binding, _ := json.Marshal([]string{"case", "manual-review", "B"})
			context, _ := json.Marshal([]string{id, anchorID, "B", typ, "policyhash", "10", "1", "", kind, wsHash(binding)})
			aad = base64.StdEncoding.EncodeToString(context)
			aadHash = wsHash(context)
		}
		sig := ed25519.Sign(keys[kind], []byte("DOC|"+id+"|datahash|"+aadHash+"|policyhash|"+nonce))
		f := []string{id, "B", typ, "bafy-data", "bafy-key", "datahash", "keyhash", "versions", aadHash, "policyhash", "1", "", anchorID, kind, wsHash(sig), nonce}
		raw, _ := json.Marshal(f)
		root := wsHash(append([]byte("leaf:"), raw...))
		must(invoke(kind, "anchor.publish", 0, WorkspaceAnchor{ID: anchorID, Owner: orgs[kind], Root: root, ManifestCID: "bafy-evidence-" + id, VersionDigest: wsHash([]byte("v1")), Count: 1, Epoch: 1}))
		out := map[string]interface{}{"evidence": &WorkspaceEvidence{Anchor: anchorID, Fields: f, OwnerSignature: base64.StdEncoding.EncodeToString(sig)}}
		if typ == "review_report" {
			out["aad"] = aad
			out["caseId"] = "manual-review"
			out["resolutionDigest"] = wsHash([]byte("passed"))
		}
		return out
	}
	if e = invoke("factory", "process", 3, map[string]string{}); e == nil {
		t.Fatal("processing without anchored evidence accepted")
	}
	processing := evidence("factory", "processing_record", "processing-1")
	wrong := evidence("factory", "processing_record", "wrong-batch")
	wrong["evidence"].(*WorkspaceEvidence).Fields[1] = "OTHER"
	if e = invoke("factory", "process", 3, wrong); e == nil {
		t.Fatal("cross-batch evidence accepted")
	}
	must(invoke("factory", "process", 3, processing))
	must(invoke("logistics", "dispatch", 4, evidence("logistics", "shipping_record", "shipping-1")))
	must(invoke("logistics", "freeze", 5, map[string]string{}))
	if e = invoke("shop", "receive", 6, map[string]string{}); e == nil {
		t.Fatal("frozen batch accepted")
	}
	if e = invoke("logistics", "release", 6, map[string]string{}); e == nil {
		t.Fatal("carrier authorized its own release")
	}
	if e = invoke("quality", "release", 6, map[string]string{}); e == nil {
		t.Fatal("release without new review accepted")
	}
	must(invoke("quality", "case.review", 6, evidence("quality", "review_report", "review-1")))
	must(invoke("quality", "release", 7, map[string]string{"reviewDocumentId": "review-1"}))
	must(invoke("shop", "receive", 8, evidence("shop", "handover_record", "handover-1")))
	if e = invoke("shop", "sell", 9, evidence("shop", "sales_record", "sales-1")); e == nil {
		t.Fatal("retired separate sales step accepted")
	}
	raw, e := s.GetWorkspaceBatch(ctx, "B")
	must(e)
	var result WorkspaceBatch
	must(json.Unmarshal([]byte(raw), &result))
	if result.Status != "received" || result.Revision != 9 || result.ReportVersion != 2 || len(result.Events) != 9 {
		t.Fatal("unexpected final history", raw)
	}
	if len(result.Evidence) != 3 || result.Evidence["receive"] != "handover-1" {
		t.Fatal("stage evidence not retained in public trace")
	}
	ctx.SetClientIdentity(testIdentity{"operator", "Org1MSP"})
	expired, _ := json.Marshal(map[string]string{"id": "F", "kind": "farmer", "status": "approved", "validUntil": "2000-01-01"})
	must(s.RegisterWorkspaceOrganization(ctx, string(expired)))
	if e = invoke("farmer", "recall", 9, map[string]string{}); e == nil {
		t.Fatal("expired enterprise credential accepted")
	}
}

func TestLegacyNamespaceAndReadCompatibility(t *testing.T) {
	cc, e := contractapi.NewChaincode(&SmartContract{})
	if e != nil {
		t.Fatal(e)
	}
	stub := shimtest.NewMockStub("trace", cc)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	ctx.SetClientIdentity(testIdentity{"operator", "Org1MSP"})
	stub.MockTransactionStart("legacy")
	defer stub.MockTransactionEnd("legacy")
	s := new(SmartContract)
	if e = s.InitializeWorkspace(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.RegisterUser(ctx, "ws:admin", "消费者", "hash"); e == nil {
		t.Fatal("reserved namespace overwritten")
	}
	if e = s.RegisterUser(ctx, "1234567890123456789", "种植户", "hash"); e == nil {
		t.Fatal("legacy business-role bypass accepted")
	}
	if _, e = s.Uplink(ctx, "1234567890123456789", "123456789012345678", "", "", "", "", "", "", "", ""); e == nil {
		t.Fatal("legacy writes still enabled")
	}
	f := Fruit{Traceability_code: "123456789012345678"}
	f.Shop_input.Sh_Txid = "completed-sale"
	b, _ := json.Marshal(f)
	stub.PutState(f.Traceability_code, b)
	u := User{UserID: "1234567890123456789", FruitList: []*Fruit{{Traceability_code: f.Traceability_code}}}
	b, _ = json.Marshal(u)
	stub.PutState(u.UserID, b)
	list, e := s.GetAllFruitInfo(ctx)
	if e != nil || len(list) != 1 {
		t.Fatal("workspace metadata broke legacy product listing", e)
	}
	own, e := s.GetFruitList(ctx, u.UserID)
	if e != nil || len(own) != 1 || own[0].Shop_input.Sh_Txid != "completed-sale" {
		t.Fatal("stale product snapshot returned", e)
	}
}
