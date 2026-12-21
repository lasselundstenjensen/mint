package core

import "slices"

// PatchEquivalent reports whether rebased commits carry the same changes
// as the reviewed ones: the same patch-id per commit, in the same order
// (R-MRG-06). Patch-ids come from Repo.PatchIDs.
func PatchEquivalent(reviewed, rebased []string) bool {
	return slices.Equal(reviewed, rebased)
}
