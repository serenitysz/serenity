//go:build !linux && !darwin

package gcpolicy

// availableMemory is unknown here, so a large heap grows as it does by default.
func availableMemory() uint64 { return 0 }
