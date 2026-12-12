package server

import (
	"context"
	"io"
	"net/http"

	"api-audit-explorer/internal/blackbox"
)

const bbDoctorFullMaxBody = 1024

const bbDoctorFullManualCmd = "Open Windows PowerShell as administrator (right-click Start, choose Terminal (Admin)), then run: unravis-blackbox doctor"

type bbElevatedDoctorRunner interface {
	RunDoctorElevated(ctx context.Context) ([]byte, error)
}

type bbDoctorFullAnswer struct {
	Outcome  blackbox.FixOutcome `json:"outcome"`
	Report   *bbDoctorAnswer     `json:"report,omitempty"`
	Elevated bool                `json:"elevated,omitempty"`
	Reason   string              `json:"reason,omitempty"`
	Say      string              `json:"say,omitempty"`
	Next     string              `json:"next,omitempty"`
	Manual   []string            `json:"manual,omitempty"`
}

func bbDoctorFullManual() []string {
	return []string{bbDoctorFullManualCmd}
}

// bbDoctorFull handles POST /api/blackbox/this-pc/doctor/full-check.
func (h *handler) bbDoctorFull(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	if r.Body != nil {
		n, err := io.Copy(io.Discard, io.LimitReader(r.Body, bbDoctorFullMaxBody+1))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, bbFailure{
				Error:  "The request body could not be read.",
				Reason: "bad-request",
			}, 4096)
			return
		}
		if n > bbDoctorFullMaxBody {
			writeJSON(w, http.StatusRequestEntityTooLarge, bbFailure{
				Error:  "Request body is too large.",
				Reason: "body-too-large",
			}, 4096)
			return
		}
	}

	runner, ok := pc.(bbElevatedDoctorRunner)
	if !ok {
		h.event(r, "blackbox_doctor_full", "outcome", string(blackbox.FixRefused))
		writeJSON(w, http.StatusOK, bbDoctorFullAnswer{
			Outcome: blackbox.FixRefused,
			Reason:  "unavailable",
			Say:     "Running the full check with administrator rights is not available in this build.",
			Next:    "Run the command below as administrator on this PC instead.",
			Manual:  bbDoctorFullManual(),
		}, maxResponseBytes)
		return
	}

	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()

	raw, err := runner.RunDoctorElevated(ctx)
	if err != nil {
		mapped := blackbox.MapElevatedDoctorError(err)
		h.event(r, "blackbox_doctor_full", "outcome", string(mapped.Outcome))
		writeJSON(w, http.StatusOK, bbDoctorFullAnswer{
			Outcome: mapped.Outcome,
			Reason:  mapped.Reason,
			Say:     mapped.Say,
			Next:    mapped.Next,
			Manual:  bbDoctorFullManual(),
		}, maxResponseBytes)
		return
	}

	if len(raw) == 0 || len(raw) > bbDoctorMaxIn {
		h.event(r, "blackbox_doctor_full", "outcome", string(blackbox.FixFailed))
		writeJSON(w, http.StatusOK, bbDoctorFullAnswer{
			Outcome: blackbox.FixFailed,
			Reason:  "doctor-unreadable",
			Say:     "The Blackbox doctor did not answer in a form this app understands.",
			Next:    "Run the command below as administrator on this PC instead.",
			Manual:  bbDoctorFullManual(),
		}, maxResponseBytes)
		return
	}

	ans, ok := parseBBDoctorAnswer(raw)
	if !ok {
		h.event(r, "blackbox_doctor_full", "outcome", string(blackbox.FixFailed))
		writeJSON(w, http.StatusOK, bbDoctorFullAnswer{
			Outcome: blackbox.FixFailed,
			Reason:  "doctor-unreadable",
			Say:     "The Blackbox doctor did not answer in a form this app understands.",
			Next:    "Run the command below as administrator on this PC instead.",
			Manual:  bbDoctorFullManual(),
		}, maxResponseBytes)
		return
	}

	h.event(r, "blackbox_doctor_full", "outcome", string(blackbox.FixDone))
	writeJSON(w, http.StatusOK, bbDoctorFullAnswer{
		Outcome:  blackbox.FixDone,
		Report:   &ans,
		Elevated: true,
	}, maxResponseBytes)
}
