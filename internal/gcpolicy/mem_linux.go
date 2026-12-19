package gcpolicy

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// availableMemory is the physical memory, or the cgroup limit when the process runs in a
// container or a CI job with less: going over that gets the process killed.
func availableMemory() uint64 {
	var info syscall.Sysinfo_t
	if err := syscall.Sysinfo(&info); err != nil {
		return 0
	}

	total := uint64(info.Totalram) * uint64(info.Unit)

	for _, path := range []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"} {
		if limit := readLimit(path); limit > 0 && limit < total {
			total = limit
		}
	}

	return total
}

func readLimit(path string) uint64 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}

	// cgroup v2 writes "max" when there is no limit.
	limit, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0
	}

	return limit
}
