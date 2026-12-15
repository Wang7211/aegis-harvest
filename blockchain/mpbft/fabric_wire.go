package mpbft

// FabricBatch and FabricAudit are the canonical v1 adapter wire types. Keeping
// them here lets a read-only observer independently verify ordering evidence
// without importing Fabric's ordering service or any node private key.
type FabricBatch struct {
	PreviousHash []byte   `json:"previousHash"`
	Config       bool     `json:"config"`
	Envelopes    [][]byte `json:"envelopes"`
}
type FabricAudit struct {
	Version int   `json:"version"`
	Value   Value `json:"value"`
}
