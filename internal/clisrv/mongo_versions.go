package clisrv

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"

	"api-audit-explorer/internal/clicore"
)

// BL-AUD-061 (BL-1028): 'unravis sources mongo-versions accept --key KEY', the person's accept of a MongoDB version change. It posts to the
// dashboard's own POST /api/mongo-versions/accept through InternalCall (actor "cli"), the one route of this door that changes Unravis's own
// memory; it never reaches a MongoDB server.

const mongoVersionsAcceptPath = "/api/mongo-versions/accept"

var mongoKeyRE = regexp.MustCompile(`^[0-9a-f]{16}$`)

func mongoVersionsAccept(ctx context.Context, call InternalCall, args json.RawMessage) (any, *clicore.Error) {
	if call == nil {
		return nil, clicore.NewError(clicore.CodeEndpointUnavailable, "Accepting a MongoDB version change is not available in this app.", "")
	}
	var in struct {
		Key string `json:"key"`
	}
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || !mongoKeyRE.MatchString(in.Key) {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "The key is 16 hexadecimal characters ('unravis sources mongo-versions list' shows it).", "")
	}
	body, _ := json.Marshal(in)
	status, resp, err := call(ctx, http.MethodPost, mongoVersionsAcceptPath, body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, clicore.NewError(clicore.CodeTimeout, "The accept did not finish in time. Run 'unravis sources mongo-versions list' to see whether it was taken.", "")
		}
		return nil, clicore.NewError(clicore.CodeInternal, "The accept could not reach the app.", "")
	}
	switch {
	case status == http.StatusNotFound:
		return nil, clicore.NewError(clicore.CodeNotFound, "No MongoDB version change is waiting for that server.", "Run 'unravis sources mongo-versions list' to see the changes.")
	case status == http.StatusBadRequest:
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "The app refused the key.", "Run 'unravis sources mongo-versions list' for the keys.")
	case status == http.StatusServiceUnavailable:
		// The app's own reason: it keeps no version memory, or it could not save the decision. Both leave everything as it was.
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(resp, &e) == nil && e.Error != "" && len(e.Error) <= 300 {
			return nil, clicore.NewError(clicore.CodeEndpointUnavailable, e.Error, "")
		}
		return nil, clicore.NewError(clicore.CodeEndpointUnavailable, "The app could not take the accept. Nothing was changed; try again.", "")
	case status != http.StatusOK:
		return nil, clicore.NewError(clicore.CodeEndpointUnavailable, "The MongoDB version memory is not available in this app. Nothing was changed.", "")
	}
	var out any
	if json.Unmarshal(resp, &out) != nil {
		return nil, clicore.NewError(clicore.CodeInternal, "The app's answer could not be read.", "")
	}
	return out, nil
}
