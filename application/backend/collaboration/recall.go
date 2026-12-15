package collaboration

// Read-time derived status mirrors the chaincode's authoritative ancestry check.
// Parent history and descendant revision numbers remain unchanged by a recall.
func effectiveBatch(st *State, b *Batch) *Batch {
	copy := *b
	if b.Status == "recalled" {
		return &copy
	}
	queue := append([]string{}, b.Parents...)
	seen := map[string]bool{b.ID: true}
	for len(queue) > 0 && len(seen) <= 256 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		parent := st.Batches[id]
		if parent == nil {
			continue
		}
		if parent.Status == "recalled" {
			copy.Status = "recalled"
			copy.RecallSource = parent.ID
			return &copy
		}
		queue = append(queue, parent.Parents...)
	}
	return &copy
}
