package localci

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// PRMetadataHost optionally supplies mutable PR text without changing checkout or trust data.
type PRMetadataHost interface {
	PRMetadata(context.Context, string, int) (title, body string, labels []PRLabel, err error)
}

func (h *GHHost) PRMetadata(ctx context.Context, repo string, number int) (string, string, []PRLabel, error) {
	b, err := h.gh(ctx, "pr", "view", fmt.Sprint(number), "--repo", repo, "--json", "title,body,labels")
	if err != nil {
		return "", "", nil, err
	}
	var v struct {
		Title  string
		Body   string
		Labels []PRLabel
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return "", "", nil, err
	}
	return v.Title, v.Body, v.Labels, nil
}

func refreshPRMetadata(ctx context.Context, host Host, repo string, number int, title, body string, labels []PRLabel, logf func(string, ...any)) (string, string, []PRLabel) {
	var err error
	if h, ok := host.(PRMetadataHost); ok {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		freshTitle, freshBody, freshLabels, fetchErr := h.PRMetadata(c, repo, number)
		if fetchErr == nil {
			return freshTitle, freshBody, freshLabels
		}
		err = fetchErr
	} else {
		err = fmt.Errorf("host does not support PR metadata")
	}
	logf("cannot refresh pull request title, body and labels; using queued copy: %v", err)
	return title, body, labels
}

// logTailBytes is how much of the end of a step log is read to find its last line. A line is at most
// maxLineBytes, so this always holds the whole last line.
const logTailBytes = 2 * maxLineBytes

// logTail returns at most the last logTailBytes of the file: a step that printed without end must not be
// read whole into the agent.
func logTail(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a step log the runner wrote
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	from := max(st.Size()-logTailBytes, 0)
	return io.ReadAll(io.NewSectionReader(f, from, logTailBytes))
}

func failedStepLine(s StepResult) string {
	// A deadline explains why the runner stopped even when the last output looks successful.
	if strings.HasPrefix(s.Err, "timed out after ") {
		return ": " + s.Err
	}
	b, err := logTail(s.LogFile)
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(b)), "\n")
		if line := strings.TrimSpace(lines[len(lines)-1]); line != "" {
			return ": " + line
		}
	}
	return ""
}
