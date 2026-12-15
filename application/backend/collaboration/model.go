package collaboration

import (
	"backend/secure"
	"encoding/json"
	"time"
)

type Organization struct {
	Revision   int    `json:"revision"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Owner      string `json:"owner"`
	Status     string `json:"status"`
	License    string `json:"license"`
	MSP        int    `json:"msp"`
	Created    string `json:"created"`
	ValidUntil string `json:"validUntil"`
	ReviewNote string `json:"reviewNote"`
}
type Member struct {
	Revision   int             `json:"revision"`
	RecoveryID string          `json:"recoveryId,omitempty"`
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Org        string          `json:"org"`
	Role       string          `json:"role"`
	Status     string          `json:"status"`
	PublicKey  string          `json:"publicKey"`
	Admin      bool            `json:"admin"`
	Wallet     json.RawMessage `json:"wallet,omitempty"`
}
type Batch struct {
	ReviewedAfterFreeze bool              `json:"reviewedAfterFreeze"`
	LastReviewDocument  string            `json:"lastReviewDocument,omitempty"`
	TemperatureCases    map[string]bool   `json:"temperatureCases,omitempty"`
	Inputs              []BatchInput      `json:"inputs,omitempty"`
	LossQuantity        float64           `json:"lossQuantity"`
	InputQuantity       float64           `json:"inputQuantity"`
	AllocatedQuantity   float64           `json:"allocatedQuantity"`
	AvailableQuantity   float64           `json:"availableQuantity"`
	LegacyMinimumUsed   float64           `json:"legacyMinimumUsed"`
	AccountingVersion   int               `json:"accountingVersion"`
	AccountingStatus    string            `json:"accountingStatus"`
	Evidence            map[string]string `json:"evidence,omitempty"`
	RecallSource        string            `json:"recallSource,omitempty"`
	ID                  string            `json:"id"`
	Title               string            `json:"title"`
	Owner               string            `json:"owner"`
	Participants        map[string]string `json:"participants"`
	Parents             []string          `json:"parents"`
	Status              string            `json:"status"`
	BeforeFreeze        string            `json:"beforeFreeze"`
	Revision            int               `json:"revision"`
	Events              []Event           `json:"events"`
	Quantity            float64           `json:"quantity"`
	Unit                string            `json:"unit"`
	Origin              string            `json:"origin"`
	MinTemp             float64           `json:"minTemp"`
	MaxTemp             float64           `json:"maxTemp"`
	LastReport          string            `json:"lastReport"`
	ReportVersion       int               `json:"reportVersion"`
}
type Document struct {
	AccessScope    string          `json:"accessScope,omitempty"`
	Measurement    *Measurement    `json:"measurement,omitempty"`
	ContextDigest  string          `json:"contextDigest,omitempty"`
	CaseID         string          `json:"caseId,omitempty"`
	ID             string          `json:"id"`
	BatchID        string          `json:"batchId"`
	Owner          string          `json:"owner"`
	Org            string          `json:"org"`
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	Size           int             `json:"size"`
	Version        int             `json:"version"`
	Previous       string          `json:"previous"`
	State          string          `json:"state"`
	Policy         string          `json:"policy"`
	PolicyDigest   string          `json:"policyDigest"`
	AAD            string          `json:"aad"`
	Nonce          string          `json:"nonce"`
	DataCID        string          `json:"dataCID"`
	KeyCID         string          `json:"keyCID"`
	DataHash       string          `json:"dataHash"`
	KeyHash        string          `json:"keyHash"`
	OwnerSignature string          `json:"ownerSignature"`
	AnchorID       string          `json:"anchorId"`
	Fields         []string        `json:"fields"`
	Proof          []ProofStep     `json:"proof"`
	Grants         map[string]bool `json:"grants"`
	Created        string          `json:"created"`
	Replicas       int             `json:"replicas"`
}
type Anchor struct {
	OriginalAt    string   `json:"originalAt,omitempty"`
	ID            string   `json:"id"`
	Root          string   `json:"root"`
	ManifestCID   string   `json:"manifestCID"`
	VersionDigest string   `json:"versionDigest"`
	Owner         string   `json:"owner"`
	Epoch         int      `json:"epoch"`
	Count         int      `json:"count"`
	TxID          string   `json:"txId"`
	Documents     []string `json:"documents"`
	Created       string   `json:"created"`
}
type Share struct {
	ExpiresAt        string `json:"expiresAt,omitempty"`
	Scope            string `json:"scope,omitempty"`
	RequesterName    string `json:"requesterName,omitempty"`
	RequesterOrgName string `json:"requesterOrgName,omitempty"`
	ID               string `json:"id"`
	DocumentID       string `json:"documentId"`
	User             string `json:"user"`
	Reason           string `json:"reason"`
	Status           string `json:"status"`
	Created          string `json:"created"`
}
type Case struct {
	ReviewDocumentID string  `json:"reviewDocumentId,omitempty"`
	ReviewTxID       string  `json:"reviewTxId,omitempty"`
	ID               string  `json:"id"`
	BatchID          string  `json:"batchId"`
	Reporter         string  `json:"reporter"`
	Type             string  `json:"type"`
	Reason           string  `json:"reason"`
	Status           string  `json:"status"`
	Resolution       string  `json:"resolution"`
	Created          string  `json:"created"`
	DocumentID       string  `json:"documentId"`
	Min              float64 `json:"min"`
	Max              float64 `json:"max"`
}
type Event struct {
	ID       string          `json:"id"`
	Action   string          `json:"action"`
	Actor    string          `json:"actor"`
	Org      string          `json:"org"`
	BatchID  string          `json:"batchId"`
	Revision int             `json:"revision"`
	Data     json.RawMessage `json:"data"`
	Time     string          `json:"time"`
}
type Command struct {
	ID        string          `json:"id"`
	Actor     string          `json:"actor"`
	Payload   string          `json:"payload"`
	Signature string          `json:"signature"`
	State     string          `json:"state"`
	TxID      string          `json:"txId"`
	Error     string          `json:"error"`
	Input     json.RawMessage `json:"input"`
	Created   string          `json:"created"`
}
type ManifestObject struct {
	ID             string        `json:"id"`
	Fields         []string      `json:"fields"`
	Proof          []ProofStep   `json:"proof"`
	Header         secure.Header `json:"header"`
	OwnerSignature string        `json:"ownerSignature"`
}
type Manifest struct {
	ID       string           `json:"id"`
	Epoch    int              `json:"epoch"`
	Objects  []ManifestObject `json:"objects"`
	Versions []string         `json:"versions"`
}
type State struct {
	versions      map[string]int64
	Recoveries    map[string]*Recovery
	Organizations map[string]*Organization
	Members       map[string]*Member
	Batches       map[string]*Batch
	Documents     map[string]*Document
	Anchors       map[string]*Anchor
	Shares        map[string]*Share
	Cases         map[string]*Case
	Commands      map[string]*Command
}

func NewState() *State {
	return &State{Recoveries: map[string]*Recovery{}, Organizations: map[string]*Organization{}, Members: map[string]*Member{}, Batches: map[string]*Batch{}, Documents: map[string]*Document{}, Anchors: map[string]*Anchor{}, Shares: map[string]*Share{}, Cases: map[string]*Case{}, Commands: map[string]*Command{}}
}
func now() string { return time.Now().UTC().Format(time.RFC3339) }

var Kinds = map[string]int{"farmer": 1, "quality": 2, "factory": 3, "logistics": 4, "shop": 5}

func linked(b *Batch, org string) bool {
	if b == nil || org == "" {
		return false
	}
	for _, v := range b.Participants {
		if v == org {
			return true
		}
	}
	return false
}
func active(s *State, m *Member) bool {
	if m == nil || m.Status != "active" || m.RecoveryID != "" {
		return false
	}
	o := s.Organizations[m.Org]
	return organizationValid(o)
}
func organizationValid(o *Organization) bool {
	if o == nil || o.Status != "approved" {
		return false
	}
	if o.ValidUntil == "" {
		return true
	}
	expiry, e := time.Parse(time.RFC3339, o.ValidUntil+"T23:59:59+08:00")
	return e == nil && time.Now().Before(expiry)
}
func orgManager(s *State, m *Member, org string) bool {
	return m != nil && (m.Admin || (active(s, m) && m.Org == org && m.Role == "manager"))
}
