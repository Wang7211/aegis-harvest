package collaboration

// The public transaction contains no per-object indexes, policies, capsules or
// document arrays. Those remain in the content-addressed off-chain manifest.
func anchorPublic(a *Anchor) map[string]any {
	return map[string]any{"id": a.ID, "root": a.Root, "manifestCID": a.ManifestCID, "versionDigest": a.VersionDigest, "owner": a.Owner, "epoch": a.Epoch, "count": a.Count}
}
