package main

import (
	"context"
	"encoding/json"
	"net/http"

	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/server"
)

// mountCoverageScreen gives the dashboard's coverage screen the same tool code the command line and MCP run. It has a bridge of its
// own, so looking at the screen never spends the calls-a-minute budget of an AI tool or the command line.
func mountCoverageScreen(dashboard http.Handler, token string, mount *server.CoverageScreenMount) {
	bridge := mcp.NewLocal(dashboard, token, mcp.WithIdentifiers(true))
	bridge.OwnBlackboxLimit()
	mount.Set(func(ctx context.Context, args json.RawMessage) (any, error) {
		answer, err := bridge.Call(ctx, "blackbox_get_coverage", args)
		if err == nil {
			return answer, nil
		}
		switch mcp.Code(err) {
		case mcp.CodeBusy:
			return nil, &server.CoverageRefusal{Status: http.StatusTooManyRequests, Reason: "busy", Message: "Unravis is still reading, or was asked too often. Wait a minute, then press Try again."}
		case mcp.CodeInvalidArguments:
			return nil, &server.CoverageRefusal{Status: http.StatusBadRequest, Reason: "bad_window", Message: err.Error()}
		}
		return nil, err
	})
}
