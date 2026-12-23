//go:build !windows

package winsandbox

import (
	"context"

	"api-audit-explorer/internal/codemode"
)

type testHooks struct{}

// Available always refuses: the sandbox is built for Windows only.
func (s *Spawner) Available() error { return ErrUnsupported }

// Start always refuses.
func (s *Spawner) Start(context.Context, codemode.SpawnOptions) (codemode.Worker, error) {
	return nil, ErrUnsupported
}
