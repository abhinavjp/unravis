package cmdtree

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/update"
	"api-audit-explorer/internal/version"
)

// `unravis sources ai-readable turn-on` (BL-1007): the command line twin of "Turn on for this PC". It runs the same update.TurnOn as the
// app. Windows asks a person for an administrator; no MCP tool, Code mode function or automation profile reaches it.

const opAIReadableTurnOn = "sources.aireadable.turnon"

// aiReadableTurnOnTimeout is its default --timeout: a download, a person at a prompt and an install.
const aiReadableTurnOnTimeout = 30 * time.Minute

// aiReadableTurnOn is the seam of the verb; only a test replaces it. ok is false when this program is not in a just-for-me install.
var aiReadableTurnOn = func(ctx context.Context, getenv func(string) string) (result string, ok bool, err error) {
	exe, err := os.Executable()
	if err != nil {
		return "", false, err
	}
	// The command line program sits in the bin folder of the install.
	if !update.CanLaunch || !update.JustForMe(filepath.Dir(filepath.Dir(exe))) {
		return "", false, nil
	}
	dir, err1 := mcp.SessionDir(getenv)
	cache, err2 := os.UserCacheDir()
	keys, err3 := update.TrustedKeys()
	if err := errors.Join(err1, err2, err3); err != nil {
		return "", true, err
	}
	return update.NewTurnOn(filepath.Join(dir, "update"), cache, version.Version, keys).Do(ctx), true, nil
}

// aiReadableTurnOnError is the fixed words of every answer but done; the same facts as the page says.
func aiReadableTurnOnError(result string) *clicore.Error {
	switch result {
	case update.TurnOnCancelled:
		return clicore.NewError(clicore.CodePermissionDenied, "Windows did not get a yes from an administrator. Nothing changed.", "Run it again and approve the Windows prompt.")
	case update.TurnOnUpdate:
		return clicore.NewError(clicore.CodeUpstreamUnavailable, "A newer Unravis is out. Nothing changed.", "Update Unravis first, then run this again.")
	case update.TurnOnOffline:
		return clicore.NewError(clicore.CodeUpstreamUnavailable, "The setup program could not be downloaded. Nothing changed.", "Check the internet connection and run it again.")
	case update.TurnOnNoSetup:
		return clicore.NewError(clicore.CodeUpstreamUnavailable, "The signed release list has no setup program for this version. Nothing changed.", "Run the setup program yourself and choose everyone on this PC.")
	case update.TurnOnBlocked:
		return clicore.NewError(clicore.CodeUpstreamUnavailable, "Setup found something to fix first. Nothing changed.", `The newest log in %LOCALAPPDATA%\Unravis\setup-logs says what.`)
	case update.TurnOnPartly:
		return clicore.NewError(clicore.CodeInternal, "Setup stopped and could not put everything back.", "Run it again: setup first puts back what is left.")
	}
	return clicore.NewError(clicore.CodeInternal, "Setup did not finish. Everything it changed was put back.", `The newest log in %LOCALAPPDATA%\Unravis\setup-logs says why.`)
}

type aiReadableTurnOnData struct {
	On bool `json:"on"`
}

func (st *state) aiReadableTurnOnCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "turn-on",
		Short: "Install the key keeper on this PC, so saved links can be marked (Windows asks for an administrator)",
		Long: "For a PC where Unravis is installed just for you. It downloads the setup program of this version, checks it against the signed release list, and Windows asks once for an administrator. " +
			"Setup then installs Unravis and its key keeper in a protected folder for everyone on this PC, closes and removes your own copy of the program, and opens the installed one if yours was open. " +
			"Your cases and saved connections stay; the app then offers to move the connections to the key keeper. Anyone who signs in to this PC can use moved connections and see new cases, but cannot read the passwords. Later updates ask Windows too. " +
			"It marks nothing: the AI reader still reads nothing until a person marks a link. It is not an MCP tool or a Code mode function on purpose." +
			"\n\nExit codes: 0 done; 3 the setup program could not be had, or setup found something to fix first; 4 no administrator said yes; 2 this is not a just-for-me install; 1 setup did not finish.",
		Example:     "  unravis sources ai-readable turn-on\n  unravis sources ai-readable turn-on -o json",
		Args:        cobra.NoArgs,
		Annotations: emitting(opAIReadableTurnOn),
		RunE: func(_ *cobra.Command, _ []string) error {
			if e := st.aiReadableNoStray(); e != nil {
				return e
			}
			result, ok, err := aiReadableTurnOn(st.ctx, st.io.Getenv)
			switch {
			case !ok && err == nil:
				return clicore.NewError(clicore.CodeInvalidArgument, "This Unravis is not installed just for you, so there is nothing to turn on.", "Run: unravis sources ai-readable list")
			case err != nil:
				return aiReadableTurnOnError(update.TurnOnFailed)
			case result != update.TurnOnDone:
				return aiReadableTurnOnError(result)
			}
			return st.emit(opAIReadableTurnOn, aiReadableTurnOnData{On: true}, clicore.Meta{Coverage: "complete", Identifiers: "hidden"}, func(w io.Writer) error {
				return writeLine(w, "Unravis is on for this PC. Open it from the Start menu.")
			})
		},
	}
}
