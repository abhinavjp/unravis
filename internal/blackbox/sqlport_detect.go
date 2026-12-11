package blackbox

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	sqlPortDialTimeout   = 500 * time.Millisecond
	maxSQLPortCandidates = 8
	defaultSQLPort       = 1433
	defaultSQLInstance   = "MSSQLSERVER"
)

// SQLPortCandidate is one local SQL Server TCP port candidate discovered on this PC.
type SQLPortCandidate struct {
	Instance  string `json:"instance"`
	Port      int    `json:"port"`
	Source    string `json:"source"`
	Listening bool   `json:"listening"`
	Dynamic   bool   `json:"dynamic"`
}

// SQLInstance holds the raw TCP port configuration for one SQL Server instance.
type SQLInstance struct {
	Name        string
	StaticPort  string
	DynamicPort string
	TCPEnabled  bool
}

// SQLPortSource reads configured local SQL Server instances and their TCP ports.
type SQLPortSource interface {
	Instances() ([]SQLInstance, error)
}

func isValidSQLInstanceName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlpha := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		isDigit := c >= '0' && c <= '9'
		if !isAlpha && !isDigit && c != '_' && c != '$' && c != '#' {
			return false
		}
	}
	return true
}

func parseSQLPort(raw string) (int, bool) {
	for _, part := range strings.Split(raw, ",") {
		s := strings.TrimSpace(part)
		if s == "" || s == "0" {
			continue
		}
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 || p > 65535 {
			continue
		}
		return p, true
	}
	return 0, false
}

// DetectSQLPorts discovers local SQL Server TCP port candidates from src and probes each via dial.
func DetectSQLPorts(src SQLPortSource, dial func(port int, timeout time.Duration) error) ([]SQLPortCandidate, error) {
	var instances []SQLInstance
	var srcErr error
	if src != nil {
		instances, srcErr = src.Instances()
	}

	probe := func(port int) bool {
		if dial == nil {
			return false
		}
		return dial(port, sqlPortDialTimeout) == nil
	}

	seen := make(map[int]bool)
	var candidates []SQLPortCandidate
	for _, inst := range instances {
		if !inst.TCPEnabled || !isValidSQLInstanceName(inst.Name) {
			continue
		}
		port, ok := parseSQLPort(inst.StaticPort)
		source := "registry-static"
		dynamic := false
		if !ok {
			port, ok = parseSQLPort(inst.DynamicPort)
			if !ok {
				continue
			}
			source = "registry-dynamic"
			dynamic = true
		}
		if seen[port] {
			continue
		}
		seen[port] = true
		candidates = append(candidates, SQLPortCandidate{
			Instance:  inst.Name,
			Port:      port,
			Source:    source,
			Listening: probe(port),
			Dynamic:   dynamic,
		})
	}

	if len(candidates) == 0 {
		if probe(defaultSQLPort) {
			candidates = append(candidates, SQLPortCandidate{
				Instance:  "",
				Port:      defaultSQLPort,
				Source:    "default",
				Listening: true,
			})
		}
		return candidates, srcErr
	}

	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.Listening != b.Listening {
			return a.Listening
		}
		aDef := strings.EqualFold(a.Instance, defaultSQLInstance)
		bDef := strings.EqualFold(b.Instance, defaultSQLInstance)
		if aDef != bDef {
			return aDef
		}
		if a.Port != b.Port {
			return a.Port < b.Port
		}
		return a.Instance < b.Instance
	})

	if len(candidates) > maxSQLPortCandidates {
		candidates = candidates[:maxSQLPortCandidates]
	}
	return candidates, srcErr
}
