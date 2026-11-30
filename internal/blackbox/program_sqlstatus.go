package blackbox

import (
	"context"
	"time"
)

// SQLStatusAsker asks the installed recorder program for `sql-status --json`: a read-only verb that needs no elevation and changes
// nothing. It is the one source of the SQL words the app shows, so the app and the recorder cannot disagree about where SQL recording
// stands. The answer is raw JSON; the caller checks its shape.
type SQLStatusAsker struct {
	Elev    Elevator
	Program string
	Guard   func(program string) (release func(), err error)
}

// SQLStatus runs the verb with the caller's context (bounded by the caller) and returns the program's output.
func (a *SQLStatusAsker) SQLStatus(ctx context.Context) ([]byte, error) {
	if a.Guard != nil {
		release, err := a.Guard(a.Program)
		if err != nil {
			return nil, err
		}
		if release != nil {
			defer release()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return a.Elev.Run(ctx, a.Program, []string{"sql-status", "--json"}, false)
}
