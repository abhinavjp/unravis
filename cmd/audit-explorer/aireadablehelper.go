package main

// The elevated helper of the AI-readable switch (BL-1007). Unravis starts its own program with the Windows administrator prompt and these
// arguments: `--ai-readable-helper <request> --answer-file <path>`. It starts no server, window or tray: it shows what will be stored, asks
// the key keeper and writes one word back.

import (
	"context"
	"encoding/json"
	"os"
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
	// The answer file was made by the unprivileged app before the prompt: it is opened as it is and a link is refused.
	out, err := blackbox.OpenAnswerFile(args[2])
	if err != nil {
		return 1
	}
	defer func() { _ = out.Close() }()
	answer := aireadable.Answer{Result: aireadable.Failed}
	if r, err := aireadable.Decode(args[0]); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		answer = aireadable.Apply(ctx, r, call, confirm)
	}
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
	return server.WithAIReadable(server.AIReadableDeps{
		Call: c.Call,
		Elevate: func(ctx context.Context, args []string) ([]byte, error) {
			exe, err := os.Executable()
			if err != nil {
				return nil, err
			}
			return blackbox.OSElevator{Timeout: 5 * time.Minute}.Run(ctx, exe, args, true)
		},
	})
}
