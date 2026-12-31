package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"api-audit-explorer/internal/blackbox"
)

// blackbox_probe_connections runs the opt-in connection probes on the computer this bridge runs on. It asks no app route:
// the code and its limits are those of 'unravis blackbox probe' (internal/blackbox/connprobe.go). It takes no host and no
// path, and only the unscoped bridge of the person's own AI tool may call it.
const probeToolName = "blackbox_probe_connections"

var bbProbeRun = blackbox.RunInstalledProbes

func (b *Bridge) blackboxProbe(ctx context.Context, raw json.RawMessage) (any, error) {
	var args blackbox.ProbeRequest
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	// Every tool here is read-only. Azure's scheduled events switch a feature of the machine on at the first call, so that one
	// check is the person's command line only.
	if slices.Contains(args.Checks, blackbox.ProbeAzureEvents) {
		return nil, coded(CodeInvalidArguments, "azure-scheduled-events changes an Azure setting at its first call, so no tool runs it: a person runs unravis blackbox probe --checks azure-scheduled-events on the server")
	}
	release, err := b.bbAcquire(true)
	if err != nil {
		return nil, err
	}
	defer release()
	res, err := bbProbeRun(ctx, args)
	switch {
	case errors.Is(err, blackbox.ErrProbeRequest):
		return nil, coded(CodeInvalidArguments, err.Error())
	case errors.Is(err, blackbox.ErrProbeNoRecorder):
		return nil, coded(CodeNotFound, err.Error())
	case err != nil:
		return nil, err
	}
	return res, nil
}

func blackboxProbeTools() []map[string]any {
	checks := make([]any, 0, len(blackbox.ProbeCheckNames()))
	for _, c := range blackbox.ProbeCheckNames() {
		if c != blackbox.ProbeAzureEvents {
			checks = append(checks, c)
		}
	}
	return []map[string]any{{
		"name": probeToolName,
		"description": "Live query. A network test, run only when you call it, on the computer this tool runs on, which must have the Blackbox recorder installed. You choose the checks; none runs by default. " +
			"dns: lookup answers and time. tls: handshake time, protocol, days until the certificate chain ends and chain errors (no password is sent). proxy: whether an HTTPS request would go direct or through a proxy. cloud-metadata: AWS, Google Cloud or Azure machine type and planned maintenance. " +
			"Azure scheduled events are not offered here, because the first call switches that feature on for the machine: a person runs unravis blackbox probe --checks azure-scheduled-events on the server. " +
			"Only the dependencies already saved on that installation (Redis, MongoDB, watched file shares) and the fixed cloud metadata address are reached; no host can be given. Nothing is recorded or sent anywhere. " +
			"Names and addresses are keyed hashes (equal values hash the same on one installation) unless showNames is true; set it only when the person needs the real names, and tell them they are then part of this conversation. " +
			"Answer: at, checks, namesShown, targets[] {kind, name, port, dns, tls, proxy}, cloud and notices. Works only for an AI tool run by the person, never for an AI host with a limited grant. It counts against the Blackbox tools' limit of 6 calls a minute, one at a time.",
		"inputSchema": object(map[string]any{
			"checks":         map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": checks}, "minItems": 1, "uniqueItems": true, "description": "The checks to run. There is no default."},
			"showNames":      map[string]any{"type": "boolean", "description": "Return dependency names and addresses readable in this one answer. Default false: they are keyed hashes."},
			"timeoutSeconds": map[string]any{"type": "integer", "minimum": 1, "maximum": blackbox.ProbeMaxTimeout, "description": "Time limit of each check in seconds (default 5)."},
		}, "checks"),
		"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
	}}
}
