//go:build !windows

package localci

import "context"

func checkDockerServer(context.Context) error { return nil }
