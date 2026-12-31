//go:build !windows || !(amd64 || arm64)

package capture

import "context"

type noSession struct{}

// NewSession has no event session off 64-bit Windows.
func NewSession(Host) Session { return noSession{} }

func (noSession) Run(context.Context, func(), func(uint16, []byte), func(string)) (SessionStats, error) {
	return SessionStats{}, ErrUnsupported
}

type noIdentity struct{}

// NewIdentity names nothing off Windows.
func NewIdentity() Identity { return noIdentity{} }

func (noIdentity) Lookup(uint32) (string, int64, bool) { return "", 0, false }

type noDefender struct{}

// NewDefenderRunner has no Defender off Windows.
func NewDefenderRunner(Host) DefenderRunner { return noDefender{} }

func (noDefender) Service() (string, error)                            { return "", ErrUnsupported }
func (noDefender) Record(context.Context, int, func()) ([]byte, error) { return nil, ErrUnsupported }

// StopOrphan has nothing to stop off Windows.
func StopOrphan(Host) (bool, error) { return false, ErrUnsupported }

// RunWatchdog does nothing off Windows.
func RunWatchdog(Host, uint32, int) {}
