//go:build !windows

package main

import (
	"context"
	"errors"
)

// Off Windows there is no app pipe: the Blackbox service is Windows only. Every call fails with the fixed hand-over reason.
func realDialAppPipe(context.Context, string) (appPipeConn, error) {
	return appPipeConn{}, errors.New("the app pipe is Windows only")
}

func realOwnParent() (parent, session uint32, err error) {
	return 0, 0, errors.New("the app pipe is Windows only")
}
