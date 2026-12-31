package capabilities

import (
	"fmt"
	"strings"
)

// MaxLLMSLines is the longest llms.txt may be: it is read by an AI client, so it must stay short. 150 held for 24 tools; the two Cases
// tools (BL-951) took it to 157, so it was 160. The two Disk space tools (FID-22) took it to 164. The four ops reader tools (OPS-R5, two lines each, the need line) took it to 171, so it was 175. The five logs and diag tools and commands (BL-1022, one line each for the tools) took it to 185, so it is 190 now. The audit_get_ reads are one line each since the Patterns tool (GAP-03, BL-1075), which kept the limit where it was. The two Cases lane tools (GAP-07, GAP-11) are one line each. The next tool group should compact further instead of raising this.
// The hosts, case resource and Blackbox diagnostics reads (GAP-13, GAP-23, GAP-24) took it to 200, so it is 210 now.
// The two grant and access tools (BL-1070) were compacted with the other connections_ tools (one line each) instead of raising it.
// BL-1046: `unravis update history` adds one command line, so 211.
// BL-1069 and BL-1071 add one tool line (ledger_draft) and one line for all the sampler, environments, checklist and ledger verbs, so 213.
const MaxLLMSLines = 213

// isCaseTimelineVerb says whether a command usage is one of the four reads of a case's Tracing paper and timeline.
func isCaseTimelineVerb(usage string) bool {
	for _, v := range []string{"lanes", "tracing", "suspects", "timeline", "health", "verify"} {
		if strings.HasPrefix(usage, "unravis cases "+v+" ") {
			return true
		}
	}
	return false
}

// isCaseWrite says whether a command usage is one of the case writes or the import check (BL-954).
func isCaseWrite(usage string) bool {
	for _, v := range []string{"cases create ", "cases close ", "cases reopen ", "import check ", "import run "} {
		if strings.HasPrefix(usage, "unravis "+v) {
			return true
		}
	}
	return false
}

// isParityVerb says whether a command usage is one of the sampler, environment, checklist or ledger verbs (BL-1069, BL-1071).
func isParityVerb(usage string) bool {
	for _, v := range []string{"cases sampler", "cases environments", "cases checklist", "cases theories ", "ledger add ", "ledger set ", "ledger remove "} {
		if strings.HasPrefix(usage, "unravis "+v) {
			return true
		}
	}
	return false
}

// opsUsagePrefix starts the usage of every verb of the ops reader.
const opsUsagePrefix = "unravis ops "

// aiReadableUsagePrefix starts the usage of every verb of the AI-readable mark.
const aiReadableUsagePrefix = "unravis sources ai-readable "

// LLMS renders the short text for an AI client (the llms.txt convention: a title, a one-line quote, then plain sections). It is made
// from the manifest and nothing else, always with LF line ends.
func LLMS(m Manifest) string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	line("# %s", m.Name)
	line("")
	line("> %s", m.Summary)
	line("")
	line("Generated from the real tool list, command tree and code mode declarations (schema version %d). Full detail: unravis capabilities -o json.", m.SchemaVersion)
	line("")
	line("## Needs")
	line("Each entry below names what it needs, by these ids.")
	for _, n := range m.Needs {
		line("- %s: %s", n.ID, n.Text)
	}
	line("")
	line("## Safety")
	for _, s := range m.Safety {
		line("- %s", s)
	}
	line("")
	line("## MCP tools (%d)", len(m.MCP.Tools))
	line("Server: %s %s (%s). %s", m.MCP.Command, strings.Join(m.MCP.Args, " "), m.MCP.Transport, m.MCP.Note)
	line("Names ending in * are required. Start with audit_get_guide, then audit_list_sources.")
	for _, t := range m.MCP.Tools {
		heading := fmt.Sprintf("- %s(%s) - %s - needs: %s", t.Name, argList(t.Args), t.Data, needList(t.Needs))
		extra := limitsAndRefuses(t.Limits, t.Refuses)
		// Keep the blackbox_ tools (BL-800 and BL-823 made them all one line), the five logs and diag entries (BL-1022), the audit_get_ reads (GAP-03 added the ninth) the two Cases lane tools (GAP-07, GAP-11), the Cases list, show, health and resource tools (GAP-33), hosts_list, ledger_list, the connections_ tools (BL-1070) within
		// MaxLLMSLines without dropping their details.
		if strings.HasPrefix(t.Name, "blackbox_") || strings.HasPrefix(t.Name, "logs_") || strings.HasPrefix(t.Name, "diag_") || strings.HasPrefix(t.Name, "audit_get_") || t.Name == "cases_lanes" || t.Name == "cases_timeline" || t.Name == "cases_health" || t.Name == "ledger_draft" || strings.HasPrefix(t.Name, "servers_") || strings.HasPrefix(t.Name, "connections_") || t.Name == "update_status" || t.Name == "glossary_get" || t.Name == "cases_plan" || t.Name == "cases_list" || t.Name == "cases_show" || t.Name == "cases_resource" || t.Name == "hosts_list" || t.Name == "ledger_list" {
			line("%s. %s example: %s %s", heading, t.Summary, string(t.Example), extra)
			continue
		}
		line("%s", heading)
		line("  %s example: %s", t.Summary, string(t.Example))
		if extra != "" {
			line("  %s", extra)
		}
	}
	line("")
	line("## Command line (%d commands)", countCommands(m.CLI.Commands))
	line("%s", m.CLI.Note)
	// The ops reader has one line here, not one per verb: it is run by Salt on a server, and capabilities.json keeps every verb in full.
	var opsVerbs []string
	for _, c := range m.CLI.Commands {
		if !c.Group && strings.HasPrefix(c.Usage, opsUsagePrefix) {
			opsVerbs = append(opsVerbs, strings.TrimPrefix(c.Usage, opsUsagePrefix))
		}
	}
	// The AI-readable mark of a saved MongoDB link is the same: one line, because it is a person's own command (OPS-R4b-5B).
	var aiVerbs []string
	for _, c := range m.CLI.Commands {
		if !c.Group && strings.HasPrefix(c.Usage, aiReadableUsagePrefix) {
			aiVerbs = append(aiVerbs, strings.Fields(strings.TrimPrefix(c.Usage, aiReadableUsagePrefix))[0])
		}
	}
	// The four verbs that read the Tracing paper and the Investigation timeline of one case (GAP-07, GAP-11) are one line here too.
	caseTimelineDone := false
	// Replay and verify look at a recorded run (BL-370): they stand in the Run line of the Code mode part below.
	var recorded []string
	held := "" // the line of "blackbox disks get", put in front of the "disks plan" line
	opsDone, aiDone, caseWritesDone, parityDone := false, false, false, false
	for _, c := range m.CLI.Commands {
		if c.Group {
			continue
		}
		if strings.HasPrefix(c.Usage, aiReadableUsagePrefix) {
			if !aiDone {
				aiDone = true
				line("- unravis sources ai-readable <verb> - say which saved MongoDB links the AI reader (unravis ops live) may read: a person's command, run as administrator, not an AI tool; mark and unmark change the key keeper's policy, turn-on installs the key keeper after a Windows prompt [changes: the AI-readable mark of a saved link]. Verbs: %s. Run unravis sources ai-readable <verb> --help", strings.Join(aiVerbs, ", "))
			}
			continue
		}
		// Named on the line of blackbox_probe_connections above, to stay within MaxLLMSLines.
		if strings.HasPrefix(c.Usage, "unravis blackbox probe") {
			continue
		}
		if strings.HasPrefix(c.Usage, "unravis code replay") || strings.HasPrefix(c.Usage, "unravis code verify") {
			recorded = append(recorded, fmt.Sprintf("%s (%s; needs: %s)", c.Usage, c.Summary, needList(c.Needs)))
			continue
		}
		if isCaseWrite(c.Usage) {
			if !caseWritesDone {
				caseWritesDone = true
				line("- unravis cases create TITLE | close ID | reopen ID, and unravis import check CASE PATH | run CASE PATH - make, close or reopen a case, or import files into it: a dry run unless --yes, no case key is ever taken, one audit line each in cases-audit.jsonl; import check changes nothing [needs: app, cases] [changes: cases and their imports, only with --yes]. Run unravis <verb> --help")
			}
			continue
		}
		if isParityVerb(c.Usage) {
			if !parityDone {
				parityDone = true
				line("- unravis cases sampler|environments|checklist <verb>, cases theories ID, and unravis ledger add|set|remove - a case's sampler, environment names, checklist and theories, and the shared ledger: reads run as they are, every write is a dry run unless --yes with a start and a finish audit line; AI tools only plan (cases_plan) or draft (ledger_draft) [needs: app, cases] [changes: cases and the ledger, only with --yes]. Run unravis <verb> --help")
			}
			continue
		}
		if isCaseTimelineVerb(c.Usage) {
			if !caseTimelineDone {
				caseTimelineDone = true
				line("- unravis cases lanes|tracing|suspects|timeline|health|verify ID - read one case's Tracing paper, Investigation timeline, saved health runs and file check state, a live read each: lanes (the state of each lane, with the reason one is empty), tracing (the bars of each lane), suspects (the Suspects rail verdicts, each with why), timeline (the cross-source timeline rows), health (the saved database health runs), verify (the state of the file check) [needs: app, cases]")
			}
			continue
		}
		if strings.HasPrefix(c.Usage, opsUsagePrefix) {
			if !opsDone {
				opsDone = true
				line("- unravis ops <verb> - the one-shot read-only reader that Salt runs on a server, one JSON answer each, a UTC --from and --to for the data verbs. Verbs: %s. Run unravis ops <verb> --help, or run unravis capabilities", strings.Join(opsVerbs, ", "))
			}
			continue
		}
		s := fmt.Sprintf("- %s - %s", c.Usage, c.Summary)
		if len(c.Needs) > 0 {
			s += " [needs: " + needList(c.Needs) + "]"
		}
		if c.Changes != "" {
			s += " [changes: " + c.Changes + "]"
		}
		if c.Tool != "" {
			s += " [same as " + c.Tool + "]"
		}
		// The two Disk space commands share one line, within MaxLLMSLines and with nothing dropped.
		if strings.HasPrefix(c.Usage, "unravis blackbox disks get") {
			held = strings.TrimPrefix(s, "- ") + "; "
			continue
		}
		if held != "" && strings.HasPrefix(c.Usage, "unravis blackbox disks plan") {
			s, held = "- "+held+strings.TrimPrefix(s, "- "), ""
		}
		line("%s", s)
	}
	line("")
	line("## Code mode (%d functions)", len(m.CodeMode.Bindings))
	line("%s", m.CodeMode.Summary)
	line("- Declarations: %s. Run: %s. Example: %s. A recorded run: %s", m.CodeMode.Types, m.CodeMode.Run, m.CodeMode.Example, strings.Join(recorded, ", "))
	var names []string
	for _, f := range m.CodeMode.Bindings {
		names = append(names, f.Name)
	}
	line("- Functions: %s", strings.Join(names, ", "))
	line("- Needs: %s. Limits: %s", needList(m.CodeMode.Needs), strings.Join(m.CodeMode.Limits, "; "))
	line("- %s", m.CodeMode.Note)
	return b.String()
}

func needList(n []string) string {
	if len(n) == 0 {
		return "nothing"
	}
	return strings.Join(n, ", ")
}

func limitsAndRefuses(limits, refuses []string) string {
	var parts []string
	if len(limits) > 0 {
		parts = append(parts, "limits: "+strings.Join(limits, "; "))
	}
	if len(refuses) > 0 {
		parts = append(parts, "refuses: "+strings.Join(refuses, "; "))
	}
	return strings.Join(parts, ". ")
}

func countCommands(cs []Command) int {
	n := 0
	for _, c := range cs {
		if !c.Group {
			n++
		}
	}
	return n
}

// argList writes the top-level arguments, required ones with a star; an object argument also lists its members in braces (GAP-35: the optional ones
// too, without a star, so that the filters of a query are visible).
func argList(args []Arg) string {
	var out []string
	for _, a := range args {
		if strings.Contains(a.Name, ".") {
			continue
		}
		s := a.Name
		if a.Required {
			s += "*"
		}
		if a.Type == "object" {
			var inner []string
			for _, b := range args {
				if rest, ok := strings.CutPrefix(b.Name, a.Name+"."); ok && !strings.Contains(rest, ".") {
					// GAP-35: the optional members are shown too (without a star), so an AI sees the filters it may add
					if b.Required {
						rest += "*"
					}
					inner = append(inner, rest)
				}
			}
			if len(inner) > 0 {
				s += "{" + strings.Join(inner, ",") + "}"
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}
