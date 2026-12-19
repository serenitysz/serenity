//go:build !linux && !darwin

package gcpolicy

// availableMemory is unknown here, so the collector keeps its defaults.
func availableMemory() uint64 { return 0 }
