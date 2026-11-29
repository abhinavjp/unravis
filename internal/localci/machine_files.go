package localci

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Pause struct {
	HoldRunning bool      `json:"holdRunning"`
	At          time.Time `json:"at"`
	By          string    `json:"by"`
}
type StartInfo struct {
	Host string    `json:"host"`
	Exe  string    `json:"exe"`
	Args []string  `json:"args"`
	Dir  string    `json:"dir"`
	At   time.Time `json:"at"`
}

func slotsPath(dir, name string) string    { return filepath.Join(AgentsDir(dir), name+".slots") }
func startPath(dir, name string) string    { return filepath.Join(AgentsDir(dir), name+".start") }
func HeldPath(dir, name, id string) string { return filepath.Join(AgentsDir(dir), name+".held."+id) }
func validMachine(name string) error {
	if !ValidAgentName(name) {
		return fmt.Errorf("%q is not an agent name", name)
	}
	return nil
}
func machineWrite(dir, name, path string, v any) error {
	if err := validMachine(name); err != nil {
		return err
	}
	if err := os.MkdirAll(AgentsDir(dir), 0750); err != nil {
		return err
	}
	return writeAtomic(path, v)
}
func RequestPause(dir, name string, holdRunning bool, by string) error {
	return machineWrite(dir, name, AgentPausePath(dir, name), Pause{holdRunning, time.Now().UTC(), by})
}
func machineClear(name, path string) error {
	if err := validMachine(name); err != nil {
		return err
	}
	err := retryFS(func() error { return os.Remove(path) })
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
func ClearPause(dir, name string) error { return machineClear(name, AgentPausePath(dir, name)) }
func ReadPause(dir, name string) (Pause, bool) {
	var p Pause
	if !ValidAgentName(name) {
		return p, false
	}
	b, e := os.ReadFile(AgentPausePath(dir, name))
	if e != nil || json.Unmarshal(b, &p) != nil {
		return Pause{}, false
	}
	return p, true
}
func SetSlots(dir, name string, n int) error {
	if n < 1 || n > 64 {
		return fmt.Errorf("slots must be between 1 and 64")
	}
	return machineWrite(dir, name, slotsPath(dir, name), n)
}
func ClearSlots(dir, name string) error { return machineClear(name, slotsPath(dir, name)) }
func ReadSlots(dir, name string) (int, bool) {
	if !ValidAgentName(name) {
		return 0, false
	}
	b, e := os.ReadFile(slotsPath(dir, name))
	if e != nil {
		return 0, false
	}
	n, e := strconv.Atoi(strings.TrimSpace(string(b)))
	return n, e == nil && n >= 1 && n <= 64
}
func ReadStart(dir, name string) (StartInfo, bool) {
	var s StartInfo
	if !ValidAgentName(name) {
		return s, false
	}
	b, e := os.ReadFile(startPath(dir, name))
	if e != nil || json.Unmarshal(b, &s) != nil {
		return StartInfo{}, false
	}
	return s, true
}
func WriteStart(dir, name string, s StartInfo) error {
	return machineWrite(dir, name, startPath(dir, name), s)
}

// ListStartNames lists valid agent names with start files.
func ListStartNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(AgentsDir(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".start")
		if ok && !e.IsDir() && ValidAgentName(name) {
			names = append(names, name)
		}
	}
	return names, nil
}
