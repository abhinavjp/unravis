//go:build linux

package localci

import (
	"os"
	"strconv"
	"strings"
)

func totalRAMGb() float64 {
	b, e := os.ReadFile("/proc/meminfo")
	if e != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "MemTotal:" {
			n, _ := strconv.ParseFloat(f[1], 64)
			return n / (1 << 20)
		}
	}
	return 0
}
