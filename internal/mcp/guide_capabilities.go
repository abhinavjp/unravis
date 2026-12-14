package mcp

import "api-audit-explorer/internal/capdata"

// guideAnswer is what audit_get_guide returns: the investigation guide, the two short parts of guide_routing.go (which tool for which question, and what has no door yet), then the short list of everything Unravis offers an AI client
// (the generated llms.txt, the same text as `unravis capabilities` prints and docs/llms.txt holds). The guide text itself is unchanged and
// stays pinned by testdata/guide.sha256; the list is added after it, so the answer stays one "guide" string and the tool's output schema
// and the code mode declarations do not change.
func guideAnswer() string {
	return investigationGuide + "\n\n" + guideRouting + "\n\n## What Unravis offers an AI client\n\nThis part is generated from the real tool list, the command line and the code mode declarations. `unravis capabilities -o json` prints it in full.\n\n" + capdata.LLMS()
}
