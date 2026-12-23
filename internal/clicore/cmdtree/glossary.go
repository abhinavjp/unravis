package cmdtree

import (
	"io"
	"strings"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/glossary"
	"github.com/spf13/cobra"
)

// glossaryCmd prints the Help drawer's glossary (GAP-50, BL-1068). It is built in, so it needs no running app.
func (st *state) glossaryCmd() *cobra.Command {
	return &cobra.Command{
		Use:         "glossary [TERM]",
		Short:       "What the words on screen mean (P95, Extra waiting, ...), from the Help drawer",
		Example:     "  unravis glossary\n  unravis glossary p95\n  unravis glossary slow requests -o json",
		Args:        cobra.ArbitraryArgs,
		Annotations: emitting("glossary"),
		RunE: func(c *cobra.Command, args []string) error {
			terms := glossary.Find(strings.Join(args, " "))
			d := map[string]any{"count": len(terms), "terms": terms}
			return st.emit("glossary", d, clicore.Meta{Coverage: "complete", Identifiers: "hidden"}, func(w io.Writer) error {
				if len(terms) == 0 {
					_, err := io.WriteString(w, "No term matches. Run 'unravis glossary' to see every term.\n")
					return err
				}
				var out strings.Builder
				for i, t := range terms {
					if i > 0 {
						out.WriteString("\n")
					}
					out.WriteString(t.Term + "\n  " + t.Definition + "\n  Does not mean: " + t.NotMeaning + "\n")
					if len(t.Aliases) > 0 {
						out.WriteString("  Also: " + strings.Join(t.Aliases, ", ") + "\n")
					}
				}
				_, err := io.WriteString(w, out.String())
				return err
			})
		},
	}
}
