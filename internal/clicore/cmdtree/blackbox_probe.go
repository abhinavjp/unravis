package cmdtree

import (
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// 'unravis blackbox probe' runs the opt-in connection probes of the recorder installed on this computer. It needs no
// running app, so Salt can run it on each server; the code is the same as the MCP tool blackbox_probe_connections.

var bbProbeRun = blackbox.RunInstalledProbes

func (st *state) addBlackboxProbe(group *cobra.Command) {
	var req blackbox.ProbeRequest
	cmd := &cobra.Command{
		Use:   "probe --checks LIST",
		Short: "Test connections from this server to its saved dependencies, only when asked",
		Long: "Runs the checks you name, once, on the server where the Blackbox recorder is installed (run it as an administrator, for example through Salt). No check is on by default, nothing is scheduled, nothing is recorded or sent anywhere: the answer is only printed.\n\n" +
			"Checks: dns (name lookup answers and time), tls (handshake time, protocol, days until the certificate chain ends, chain errors), proxy (direct or through a proxy), cloud-metadata (AWS, Google Cloud or Azure machine type and planned maintenance), azure-scheduled-events.\n\n" +
			"The only addresses reached are the dependencies already saved on this installation (Redis, MongoDB, watched file shares; a host cannot be given) and the fixed cloud metadata address. " + blackbox.AzureEventsWarning + "\n\n" +
			blackbox.ShowNamesNotice + "\n\n" +
			"Examples:\n  unravis blackbox probe --checks dns,tls\n  unravis blackbox probe --checks cloud-metadata -o json\n  unravis blackbox probe --checks dns,proxy --show-names --timeout 10",
		Args:        cobra.NoArgs,
		Annotations: withRequired(emitting("blackbox.probe"), "checks"),
		RunE: func(c *cobra.Command, args []string) error {
			if len(req.Checks) == 0 {
				return usage("blackbox probe needs --checks: " + strings.Join(blackbox.ProbeCheckNames(), ", ") + ". None runs by default.")
			}
			if c.Flags().Changed("timeout") && req.TimeoutSeconds == 0 {
				return usage("--timeout is 1 to " + strconv.Itoa(blackbox.ProbeMaxTimeout) + " seconds.")
			}
			res, err := bbProbeRun(st.ctx, req)
			switch {
			case errors.Is(err, blackbox.ErrProbeRequest):
				return usage(err.Error() + ".")
			case errors.Is(err, blackbox.ErrProbeNoRecorder):
				return clicore.NewError(clicore.CodeNotFound, err.Error()+".", "Run it as an administrator on the server where the Blackbox recorder is installed.")
			case err != nil:
				return clicore.NewError(clicore.CodeInternal, "The probe could not run.", "")
			}
			ids := "masked"
			if res.NamesShown {
				ids = "shown"
			}
			return st.emit("blackbox.probe", res, clicore.Meta{Coverage: "complete", Identifiers: ids}, func(w io.Writer) error { return blackboxProbeTable(w, res) })
		},
	}
	f := cmd.Flags()
	f.StringSliceVar(&req.Checks, "checks", nil, "the checks to run, comma separated: "+strings.Join(blackbox.ProbeCheckNames(), ", ")+" (required; none is on by default)")
	f.BoolVar(&req.ShowNames, "show-names", false, "show dependency names and addresses readable in this one answer instead of keyed hashes")
	f.IntVar(&req.TimeoutSeconds, "timeout", blackbox.ProbeDefaultTimeout, "time limit of each check in seconds, 1 to "+strconv.Itoa(blackbox.ProbeMaxTimeout))
	group.AddCommand(cmd)
}

var bbProbeHeader = []string{"DEPENDENCY", "NAME", "PORT", "CHECK", "RESULT"}

func blackboxProbeTable(w io.Writer, r blackbox.ProbeAnswer) error {
	var rows [][]string
	for _, t := range r.Targets {
		add := func(check, result string) {
			rows = append(rows, []string{t.Kind, clicore.Printable(t.Name), strconv.Itoa(t.Port), check, clicore.Printable(result)})
		}
		if d := t.DNS; d != nil {
			s := d.State
			if d.State == "ok" {
				s = "ok, " + strconv.Itoa(d.Count) + " answer(s) in " + itoa(int(d.Millis)) + " ms: " + strings.Join(d.Answers, " ")
			}
			add("dns", s)
		}
		if h := t.TLS; h != nil {
			s := h.State
			if h.State == "ok" {
				s = "ok, " + h.Protocol + " in " + itoa(int(h.Millis)) + " ms"
				if h.DaysToExpiry != nil {
					s += ", " + strconv.Itoa(*h.DaysToExpiry) + " day(s) until the chain ends"
				}
				if len(h.ChainErrors) > 0 {
					s += ", chain errors: " + strings.Join(h.ChainErrors, " ")
				}
			}
			add("tls", s)
		}
		if p := t.Proxy; p != nil {
			add("proxy", strings.TrimSpace(p.State+" "+p.Route+" "+p.Proxy)+" (from "+p.Source+")")
		}
	}
	if len(rows) > 0 {
		if err := clicore.WriteTable(w, bbProbeHeader, rows); err != nil {
			return err
		}
	}
	events := func(list []blackbox.ProbeCloudEvent) error {
		for _, e := range list {
			if err := writeLine(w, "  "+clicore.Printable(strings.Join(strings.Fields(e.Kind+" "+e.State+" "+e.NotBefore+" "+e.NotAfter), " "))); err != nil {
				return err
			}
		}
		return nil
	}
	if c := r.Cloud; c != nil {
		line := "Cloud: no metadata service answered."
		if c.State == "ok" {
			line = "Cloud: " + c.Provider + ", machine type " + clicore.Printable(c.MachineType) + ", " + strconv.Itoa(len(c.Maintenance)) + " planned event(s)."
			if len(c.Unread) > 0 {
				line += " Not read: " + strings.Join(c.Unread, ", ") + "."
			}
		}
		if err := writeLine(w, line); err != nil {
			return err
		}
		if err := events(c.Maintenance); err != nil {
			return err
		}
	}
	if a := r.AzureEvents; a != nil {
		line := "Azure scheduled events: not available (not an Azure machine, or no answer in time)."
		if a.State == "ok" {
			line = "Azure scheduled events: " + strconv.Itoa(len(a.Events)) + "."
		}
		if err := writeLine(w, line); err != nil {
			return err
		}
		if err := events(a.Events); err != nil {
			return err
		}
	}
	for _, n := range r.Notices {
		if err := writeLine(w, "Note: "+clicore.Printable(n)); err != nil {
			return err
		}
	}
	return nil
}
