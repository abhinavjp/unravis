package main

import (
	"fmt"
	"io"

	"api-audit-explorer/internal/blackbox"
)

// security-names (BL-1674): the only view of the security filter driver names. Recordings hold placeholders.
func runSecurityNames(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		_, _ = fmt.Fprintln(stderr, "security-names takes no options")
		return exitUsage
	}
	names, err := blackbox.LocalSecurityNames()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "security-names: "+err.Error())
		return exitFail
	}
	_, _ = fmt.Fprintln(stdout, "These names show what defends this server. Do not paste them into a ticket or a chat.")
	for _, n := range names {
		loaded := "not loaded"
		if n.Loaded {
			loaded = "loaded"
		}
		_, _ = fmt.Fprintf(stdout, "%-18s %-18s %-11s %s\n", n.ID, n.Class, loaded, n.Name)
	}
	return exitOK
}
