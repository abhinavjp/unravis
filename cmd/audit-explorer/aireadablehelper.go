package main

// The elevated helper of the AI-readable switch (BL-1007). Unravis starts its own program with the Windows administrator prompt and these
// arguments: `--ai-readable-helper <request> --answer-file <path>`. It starts no server, window or tray: it shows what will be stored, asks
// the key keeper and writes one word back.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"api-audit-explorer/internal/aireadable"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/server"
)

// runAIReadableHelper returns the exit code. args are the arguments after the helper flag.
func runAIReadableHelper(args []string, call aireadable.Call, confirm aireadable.Confirm) int {
	if len(args) != 3 || args[1] != blackbox.AnswerFileFlag {
		return 2
	}
	// Nothing is opened or changed until the path is one the app makes and the request is good; it is written only after the person decided.
	if blackbox.CheckAnswerSlot(args[2]) != nil {
		return 1
	}
	r, err := aireadable.Decode(args[0])
	if err != nil {
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	answer := aireadable.Apply(ctx, r, call, confirm)
	// The answer file was made by the unprivileged app before the prompt: it is checked again, opened as it is and a link is refused.
	if blackbox.CheckAnswerSlot(args[2]) != nil {
		return 1
	}
	out, err := blackbox.OpenAnswerFile(args[2])
	if err != nil {
		return 1
	}
	defer func() { _ = out.Close() }()
	if json.NewEncoder(out).Encode(answer) != nil {
		return 1
	}
	return 0
}

// keeperPipeCall asks the installed key keeper on its fixed pipe (the environment is never read).
func keeperPipeCall(ctx context.Context, op string, args, out any) error {
	return keeper.NewClient(keeper.NewPipeDialer(datadir.DefaultPipe)).Call(ctx, op, args, out)
}

// aiReadableOption wires the screen to the key keeper and to the administrator prompt. The helper is this same program.
func aiReadableOption(c *keeper.Client) server.Option {
	exe, exeErr := os.Executable()
	// Hashed as early as possible: a program swapped after this start is not elevated.
	startSum := sync.OnceValues(func() (string, error) { return blackbox.OSEnv{}.FileSHA256(exe) })
	go func() { _, _ = startSum() }()
	elevator := blackbox.OSElevator{Timeout: 5 * time.Minute}
	return server.WithAIReadable(server.AIReadableDeps{
		Call: c.Call,
		Elevate: func(ctx context.Context, args []string) ([]byte, error) {
			if exeErr != nil {
				return nil, exeErr
			}
			sum, err := startSum()
			if err != nil {
				return nil, fmt.Errorf("%w: %w", blackbox.ErrUnsafeProgram, err)
			}
			return elevateSelf(ctx, elevator, func(p string) (string, func(), error) { return blackbox.GuardSelf(p, sum) }, exe, args)
		},
	})
}

// elevateSelf runs this program as administrator only while the guard holds it locked.
func elevateSelf(ctx context.Context, elev blackbox.Elevator, guard func(string) (string, func(), error), exe string, args []string) ([]byte, error) {
	checked, release, err := guard(exe)
	if err != nil {
		return nil, err
	}
	defer release()
	return elev.Run(ctx, checked, args, true)
}
