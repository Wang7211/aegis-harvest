package chaincode

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"github.com/hyperledger/fabric-chaincode-go/shimtest"
	"github.com/hyperledger/fabric-contract-api-go/contractapi"
	"testing"
)

func TestRestrictedTemperatureServiceRequiresBoundIssuerEvidence(t *testing.T) {
	cc, e := contractapi.NewChaincode(&SmartContract{})
	if e != nil {
		t.Fatal(e)
	}
	stub := shimtest.NewMockStub("temperature", cc)
	ctx := new(contractapi.TransactionContext)
	ctx.SetStub(stub)
	ctx.SetClientIdentity(testIdentity{"operator", "Org1MSP"})
	stub.MockTransactionStart("temperature")
	defer stub.MockTransactionEnd("temperature")
	s := new(SmartContract)
	if e = s.InitializeWorkspace(ctx); e != nil {
		t.Fatal(e)
	}
	ownerPublic, ownerKey, _ := ed25519.GenerateKey(rand.Reader)
	servicePublic, serviceKey, _ := ed25519.GenerateKey(rand.Reader)
	for _, identity := range []WorkspaceIdentity{{ID: "carrier", Org: "L", MSP: "Org4MSP", Kind: "logistics", Active: true, PublicKey: base64.StdEncoding.EncodeToString(ownerPublic)}, {ID: "exception-service", Org: "platform", MSP: "Org1MSP", Kind: "exception", Active: true, PublicKey: base64.StdEncoding.EncodeToString(servicePublic)}} {
		raw, _ := json.Marshal(identity)
		if e = s.RegisterWorkspaceIdentity(ctx, string(raw)); e != nil {
			t.Fatal(e)
		}
	}
	wsPut(ctx, "batch:B", WorkspaceBatch{ID: "B", Quantity: 100, Unit: "kg", Status: "in_transit", Revision: 4, AccountingVersion: 1, Participants: map[string]string{"logistics": "L"}})
	digest := wsHash([]byte("signed measurement"))
	aad, _ := json.Marshal([]string{"D", "A", "B", "temperature_csv", "policyhash", "10", "1", "", "carrier", digest})
	aadHash := wsHash(aad)
	nonce := "AAAAAAAAAAAAAAAA"
	sig := ed25519.Sign(ownerKey, []byte("DOC|D|datahash|"+aadHash+"|policyhash|"+nonce))
	fields := []string{"D", "B", "temperature_csv", "bafy-data", "bafy-key", "datahash", "keyhash", "versions", aadHash, "policyhash", "1", "", "A", "carrier", wsHash(sig), nonce}
	leaf, _ := json.Marshal(fields)
	wsPut(ctx, "anchor:A", WorkspaceAnchor{ID: "A", Owner: "L", Root: wsHash(append([]byte("leaf:"), leaf...)), Epoch: 1, Count: 1})
	data := map[string]interface{}{"evidence": &WorkspaceEvidence{Anchor: "A", Fields: fields, OwnerSignature: base64.StdEncoding.EncodeToString(sig)}, "aad": base64.StdEncoding.EncodeToString(aad), "summaryDigest": digest, "outOfRange": true}
	invoke := func(id, action string) error {
		raw, _ := json.Marshal(data)
		ev := WorkspaceEvent{ID: id, Action: action, Actor: "exception-service", Org: "platform", BatchID: "B", Data: raw}
		payload, _ := json.Marshal(ev)
		_, e := s.RecordWorkspaceEvent(ctx, string(payload), base64.StdEncoding.EncodeToString(ed25519.Sign(serviceKey, payload)))
		return e
	}
	if e = invoke("alert-1", "temperature.alert"); e != nil {
		t.Fatal(e)
	}
	var b WorkspaceBatch
	wsRead(ctx, "batch:B", &b)
	if b.Status != "frozen" || b.BeforeFreeze != "in_transit" || !b.TemperatureCases["case_temp_D"] {
		t.Fatal("temperature safety state not recorded")
	}
	data["summaryDigest"] = wsHash([]byte("forged"))
	if e = invoke("alert-2", "temperature.alert"); e == nil {
		t.Fatal("unbound summary accepted")
	}
	if e = invoke("wrong-role", "anchor.update"); e == nil {
		t.Fatal("exception service escaped its restricted action")
	}
}
