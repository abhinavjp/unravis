package codemode

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/codemode/privacy"
	"api-audit-explorer/internal/codemode/wire"
	"api-audit-explorer/internal/jcs"
)

// Replay (BL-370, spec 04 D12) runs a recorded script again in a fresh worker and says whether it ends the same way. No tool runs: every
// answer is the stored copy of the answer the script got the first time, given in the order in which the calls finished then. The clock
// stands still at the recorded start and the random numbers have the recorded seed.
//
// What it returns is the comparison and never the result, the log or an answer, so a replay shows nothing that the record did not. It
// writes nothing to the case.
//
// Honest limits. A script whose result depends on how much time went by (a second Date.now(), a performance.now()) ends differently on
// the frozen clock: that is reported as a different result, not as an error. So is a script that a newer worker runs differently, which
// is why SameWorker is in the answer. The record holds a hash of the tool list and not the list, so a script that looks at which tools
// there are can end otherwise when they changed: SameTools says whether they are the same. The log is not compared.

// ReplayRequest names the run. Surface and AllowIdentifiers mean what they mean in a RunRequest.
type ReplayRequest struct {
	CaseID           string
	RunID            string
	Surface          string
	AllowIdentifiers bool // needed for a run that was recorded with identifiers shown
}

// ReplayResult is how the replay compares with the record.
type ReplayResult struct {
	V              int    `json:"v"`
	RunID          string `json:"runId"`
	Same           bool   `json:"same"`   // the same ending, and the same result to the byte or the same text of a script error
	Status         string `json:"status"` // how the replay ended
	RecordedStatus string `json:"recordedStatus"`
	ErrorCode      string `json:"errorCode,omitempty"`
	RecordedError  string `json:"recordedErrorCode,omitempty"`
	OtherErrorText bool   `json:"otherErrorText,omitempty"` // both ended with a script error, with another text
	ResultHash     string `json:"resultSha256,omitempty"`
	RecordedHash   string `json:"recordedResultSha256,omitempty"`
	Calls          int    `json:"calls"`
	SameWorker     bool   `json:"sameWorker"` // the very worker file that made the record
	SameTools      bool   `json:"sameTools"`  // the script was offered the tools it had the first time
	DurationMS     int64  `json:"durationMs"`
}

// VerifyResult is the check of the whole code-run record of a case.
type VerifyResult struct {
	V            int             `json:"v"`
	OK           bool            `json:"ok"`
	Runs         int             `json:"runs"`
	OpenRuns     int             `json:"openRuns"`
	Rows         int64           `json:"rows"`
	HeadN        int64           `json:"headN"`
	Head         string          `json:"head"` // note it down: it is the only way to see later that rows were cut off the end
	Problems     []VerifyProblem `json:"problems"`
	MoreProblems bool            `json:"moreProblems"`
	Warnings     []string        `json:"warnings"`
}

// VerifyProblem is one failed check. It never holds content of the record.
type VerifyProblem struct {
	N      int64  `json:"n"`
	RunID  string `json:"runId,omitempty"`
	Check  string `json:"check"`
	Detail string `json:"detail"`
}

// replayable are the endings that the script itself decides, so that a second run can be expected to end the same way. A run that was
// ended by a clock, by a person or by a fault is not one of them.
var replayable = []string{"", CodeScriptError, CodeTicks, CodeOOM, CodeStack, CodeOutputTooLarge}

// replayIdle is how long a replayed script may stay silent while it waits for an answer that the record does not give yet. Such a script
// waits for ever; without this it would hold one of the two slots for the whole time limit. It may also be computing, so it is not short.
const replayIdle = 30 * time.Second

// mayReplay is the switch and the permission of a run: a replay runs a script too.
func (b *Broker) mayReplay(ctx context.Context, caseID, surface string) (Settings, error) {
	var set Settings
	if b.cfg.Settings != nil {
		set = b.cfg.Settings()
	}
	if !set.Enabled {
		return set, refuse(CodeModeOff, plain[CodeModeOff])
	}
	if surface != "cli" && surface != "ui" {
		return set, refuse(CodeBadRequest, "surface must be cli or ui")
	}
	if b.cfg.Authorize != nil {
		if err := b.cfg.Authorize(ctx, RunRequest{CaseID: caseID, Surface: surface}); err != nil {
			var ref *Refusal
			if errors.As(err, &ref) {
				return set, ref
			}
			return set, refuse(CodeDenied, plain[CodeDenied])
		}
	}
	return set, nil
}

// Verify recomputes the hash chain of the code runs of a case from its rows. It runs no script and answers with counts and hashes only, so
// it works with code mode switched off: a record can be checked by somebody who does not want scripts to run.
func (b *Broker) Verify(ctx context.Context, caseID string) (VerifyResult, error) {
	store, id, err := b.cfg.Cases(ctx, caseID)
	if err != nil || store == nil {
		return VerifyResult{}, refuse(CodeNoCase, plain[CodeNoCase])
	}
	r, done, err := b.reader(ctx, id, RunRequest{})
	if err != nil {
		return VerifyResult{}, err
	}
	defer done()
	rep, err := store.VerifyCodeChain(r.ctx, nil)
	if err != nil {
		return VerifyResult{}, r.readError(err)
	}
	out := VerifyResult{V: 1, OK: rep.OK, Runs: rep.Runs, OpenRuns: rep.OpenRuns, Rows: rep.Rows, HeadN: rep.HeadN, Head: rep.Head,
		Problems: []VerifyProblem{}, MoreProblems: rep.MoreProblems, Warnings: append([]string{}, rep.Warnings...)}
	for _, p := range rep.Problems {
		out.Problems = append(out.Problems, VerifyProblem(p))
	}
	return out, nil
}

// reader puts work that reads the record of a case among the live runs before it reads anything, so closing the case, a key change or a
// lock ends it as it ends a run. It has a key of its own: the run it reads may be read twice at once. The caller calls done.
func (b *Broker) reader(ctx context.Context, caseID string, req RunRequest) (r *run, done func(), err error) {
	now := b.cfg.Now()
	key, err := casestore.NewRunID(now)
	if err != nil {
		return nil, nil, refuse(CodeInternal, plain[CodeInternal])
	}
	r = &run{b: b, id: key, caseID: caseID, req: req, start: now, parent: ctx, usedIDs: map[int64]bool{}, tools: slices.Clone(b.tools)}
	r.timer.now = b.cfg.Now
	r.timer.kick = make(chan struct{}, 1)
	r.ctx, r.cancel = context.WithTimeout(ctx, b.runCap)
	r.callsCtx, r.callsCancel = context.WithCancel(r.ctx)
	b.mu.Lock()
	b.active[key] = r
	b.mu.Unlock()
	return r, func() {
		r.cancel()
		b.mu.Lock()
		delete(b.active, key)
		b.mu.Unlock()
	}, nil
}

// readError is what reading the record ended with: the reason the work was ended, when that is why it failed.
func (r *run) readError(err error) error {
	if r.ctx.Err() == nil {
		return err
	}
	r.settleCause()
	r.mu.Lock()
	defer r.mu.Unlock()
	return refuse(r.cause.code, plain[r.cause.code])
}

// Replay runs a recorded run again. Everything that stops it from being compared is a Refusal: replay_not_possible (the record does not
// hold what it takes), verify_failed (the record was changed) and replay_divergence (the script asked for something else than it did).
func (b *Broker) Replay(ctx context.Context, req ReplayRequest) (ReplayResult, error) {
	set, err := b.mayReplay(ctx, req.CaseID, req.Surface)
	if err != nil {
		return ReplayResult{}, err
	}
	if !casestore.ValidRunID(req.RunID) {
		return ReplayResult{}, refuse(CodeBadRequest, "That is not a run id.")
	}
	if b.cfg.Spawner == nil || b.cfg.Spawner.Available() != nil {
		return ReplayResult{}, refuse(CodeSandboxUnavailable, plain[CodeSandboxUnavailable])
	}
	select {
	case b.slots <- struct{}{}:
		defer func() { <-b.slots }()
	default:
		return ReplayResult{}, refuse(CodeBusy, plain[CodeBusy])
	}
	store, caseID, err := b.cfg.Cases(ctx, req.CaseID)
	if err != nil || store == nil {
		return ReplayResult{}, refuse(CodeNoCase, plain[CodeNoCase])
	}
	r, done, err := b.reader(ctx, caseID, RunRequest{Surface: req.Surface})
	if err != nil {
		return ReplayResult{}, err
	}
	defer done()
	rec, calls, answers, err := b.readRecord(r.ctx, store, req)
	if err == nil {
		err = r.ctx.Err() // told to stop when the last read was done: no script starts
	}
	if err != nil {
		return ReplayResult{}, r.readError(err)
	}
	r.allow, r.guard = rec.AllowIdentifiers, privacy.NewGuard(rec.AllowIdentifiers)

	p := &replay{calls: calls, answers: answers, wireID: make([]int64, len(calls))}
	out := r.guardedReplay(set, rec, p)
	r.finishWatchers()
	// A run over MCP had the tools of its grant and not all of them.
	sameTools := rec.Surface != "mcp" && rec.ToolSchemaHash == b.schema
	if out.fail != nil && out.fail.code == CodeReplayDivergence && !sameTools {
		out.fail = &failure{code: CodeReplayNotPossible, detail: "The script did not make the same tool calls, and it was not offered the same tools either. That says nothing about the record."}
	}
	if out.fail != nil && !slices.Contains(replayable, out.fail.code) {
		return ReplayResult{}, refuse(out.fail.code, errorText(out.fail))
	}

	res := ReplayResult{V: 1, RunID: rec.RunID, Status: statusFor(out.fail), RecordedStatus: rec.Status, RecordedError: rec.ErrorCode, RecordedHash: rec.ResultHash,
		Calls: len(calls), SameWorker: out.workerSH == rec.WorkerSHA256, SameTools: sameTools, DurationMS: b.cfg.Now().Sub(r.start).Milliseconds()}
	if out.fail != nil {
		res.ErrorCode = out.fail.code
		res.OtherErrorText = out.fail.code == CodeScriptError && rec.ErrorCode == CodeScriptError &&
			casestore.StoredErrorText(errorText(out.fail), rec.AllowIdentifiers) != rec.ErrorText
	} else {
		res.ResultHash = casestore.SHA256Hex(out.result)
	}
	res.Same = res.Status == res.RecordedStatus && res.ErrorCode == res.RecordedError && res.ResultHash == res.RecordedHash && !res.OtherErrorText
	return res, nil
}

// readRecord reads the run and the stored answers and refuses a record that is changed or not complete. The whole chain is checked first:
// it binds the source, the seed and every call, so a replay never runs a script that somebody put into the record.
func (b *Broker) readRecord(ctx context.Context, store casestore.CodeRunStore, req ReplayRequest) (casestore.CodeRun, []casestore.CodeCall, [][]byte, error) {
	no := func(code, msg string) (casestore.CodeRun, []casestore.CodeCall, [][]byte, error) {
		return casestore.CodeRun{}, nil, nil, refuse(code, msg)
	}
	rep, err := store.VerifyCodeChain(ctx, nil)
	if err != nil {
		return casestore.CodeRun{}, nil, nil, err
	}
	if !rep.OK {
		return no(CodeVerifyFailed, plain[CodeVerifyFailed])
	}
	rec, err := store.GetRun(ctx, req.RunID)
	switch {
	case errors.Is(err, casestore.ErrRunNotFound):
		return no(CodeNoRun, plain[CodeNoRun])
	case errors.Is(err, casestore.ErrCodeTampered):
		return no(CodeVerifyFailed, plain[CodeVerifyFailed])
	case err != nil:
		return casestore.CodeRun{}, nil, nil, err
	}
	if rec.AllowIdentifiers && (!req.AllowIdentifiers || !b.cfg.AllowIdentifiers) {
		return no(CodeDenied, "The run was made with identifiers shown. Replaying it needs the same permission.")
	}
	switch {
	case rec.Status == casestore.RunRunning:
		return no(CodeReplayNotPossible, "The run has not ended yet.")
	case !slices.Contains(replayable, rec.ErrorCode):
		return no(CodeReplayNotPossible, "The run was stopped from outside the script (its time, a cancel or a fault), so it cannot be repeated.")
	case rec.StrippedJSHash == "":
		return no(CodeReplayNotPossible, "The script never ran.")
	}
	calls, err := store.RunCalls(ctx, req.RunID)
	if err != nil {
		return casestore.CodeRun{}, nil, nil, err
	}
	slices.SortFunc(calls, func(x, y casestore.CodeCall) int { return x.Seq - y.Seq })
	answers := make([][]byte, len(calls))
	done := make([]bool, len(calls))
	for i, c := range calls {
		// Both numbers count from 1 without a gap; the chain does not say so, and the loop below relies on it.
		if c.Seq != i+1 || c.DoneSeq < 1 || c.DoneSeq > len(calls) || done[c.DoneSeq-1] {
			return no(CodeVerifyFailed, plain[CodeVerifyFailed])
		}
		done[c.DoneSeq-1] = true
		if c.ArgsState != casestore.ArgsKept || c.BlobState != casestore.BlobKept {
			return no(CodeReplayNotPossible, "The answers of its tool calls were not kept, so the run cannot be repeated. It can still be verified.")
		}
		answers[i], err = store.CallResult(ctx, req.RunID, c.Seq)
		switch {
		case errors.Is(err, casestore.ErrCodeTampered):
			return no(CodeVerifyFailed, plain[CodeVerifyFailed])
		case err != nil:
			return casestore.CodeRun{}, nil, nil, err
		}
	}
	return rec, calls, answers, nil
}

// replay is the recorded side of the run: calls and answers are in the order of seq.
type replay struct {
	calls   []casestore.CodeCall
	answers [][]byte
	wireID  []int64 // the id the worker gave the call, 0 while it was not made
	made    int
	given   int // answers sent, in the order of done_seq
}

// take matches one call of the worker with the record. False: the script did something else than it did the first time.
func (p *replay) take(c wire.Call) bool {
	if p.made >= len(p.calls) {
		return false
	}
	want := p.calls[p.made]
	args, bad := cleanArgs(c.Args)
	if bad != "" && want.Status != casestore.CallDenied {
		return false
	}
	canon, err := jcs.Canonicalize(args)
	if err != nil || c.Tool != want.Tool || !bytes.Equal(canon, []byte(want.ArgsJSON)) {
		return false
	}
	p.wireID[p.made] = c.ID
	p.made++
	return true
}

// next is the call whose answer comes next in the recorded order, if the script has made it already.
func (p *replay) next() (i int, ok bool) {
	i = slices.IndexFunc(p.calls, func(c casestore.CodeCall) bool { return c.DoneSeq == p.given+1 })
	return i, i >= 0 && i < p.made
}

// guardedReplay is runReplay under a recover, as guardedRun is for a run.
func (r *run) guardedReplay(set Settings, rec casestore.CodeRun, p *replay) (out outcome) {
	defer func() {
		if e := recover(); e != nil {
			r.fail(CodeInternal, "")
			out = outcome{fail: &failure{code: CodeInternal}}
			r.killWorker()
		}
	}()
	return r.runReplay(set, rec, p)
}

func (r *run) runReplay(set Settings, rec casestore.CodeRun, p *replay) (out outcome) {
	ended := func(code string) outcome {
		r.fail(code, "")
		r.mu.Lock()
		defer r.mu.Unlock()
		out.fail = r.cause
		return out
	}
	js, sf := strip(rec.Source)
	if sf != nil || hashHex(js) != rec.StrippedJSHash {
		// The source is the recorded one (the chain was checked), so it is this version of the app that reads it differently.
		out.fail = &failure{code: CodeReplayNotPossible, detail: "This version of Unravis translates the script differently, so the run cannot be repeated."}
		return out
	}
	defer func() {
		if r.worker != nil {
			r.reap(r.worker)
		}
	}()
	frames, ok := r.startWorker(set, &out)
	if !ok {
		if out.fail == nil {
			r.mu.Lock()
			out.fail = r.cause
			r.mu.Unlock()
		}
		return out
	}
	frame, err := wire.Marshal(wire.Run{T: wire.TypeRun, JS: js, Tools: r.tools, Limits: workerLimits(),
		Clock: wire.Clock{Mode: string(privacy.ClockFrozen), BaseMs: rec.ClockMS}, Seed: rec.Seed})
	if err != nil || wire.WriteFrame(r.worker.Stdin(), frame) != nil {
		return ended(CodeWorkerCrashed)
	}
	// Nothing outside is waited for, so the clock of the script never stands still. A script that waits for an answer that is not next in
	// the record is stopped after replayIdle: that is a divergence too.
	r.timer.begin()
	// Answers are written on the side, as in a run: a worker that is itself writing would not read them, and nobody would read it.
	rets := make(chan []byte, len(p.calls))
	defer close(rets)
	go func() {
		for f := range rets {
			if wire.WriteFrame(r.worker.Stdin(), f) != nil {
				return // the script is over and did not wait for this one; if it is not, the read below says so
			}
		}
	}()
	defer r.watchScriptTime(MaxTimeout)()
	idle := time.NewTimer(r.b.replayIdle)
	defer idle.Stop()
	for {
		idle.Reset(r.b.replayIdle)
		var fr frameResult
		select {
		case fr = <-frames:
		case <-idle.C:
			if p.made > p.given {
				return ended(CodeReplayDivergence)
			}
			continue
		case <-r.ctx.Done():
			r.settleCause()
			r.mu.Lock()
			out.fail = r.cause
			r.mu.Unlock()
			if out.fail.code == CodeWall { // the recorded run ended by itself
				out.fail = &failure{code: CodeReplayDivergence}
			}
			return out
		}
		if fr.err != nil {
			return ended(CodeWorkerCrashed)
		}
		switch typ, _ := wire.PeekType(fr.data); typ {
		case wire.TypeCall:
			var c wire.Call
			if wire.Decode(fr.data, &c) != nil || c.ID <= 0 || r.usedIDs[c.ID] {
				return ended(CodeBadFrame)
			}
			r.usedIDs[c.ID] = true
			if !p.take(c) {
				return ended(CodeReplayDivergence)
			}
			for i, ok := p.next(); ok; i, ok = p.next() {
				ret, err := wire.Marshal(wire.Ret{T: wire.TypeRet, ID: p.wireID[i], OK: true, Result: p.answers[i]})
				if err != nil {
					return ended(CodeInternal)
				}
				p.given++
				rets <- ret // never blocks: there is room for every answer
			}
		case wire.TypeDone:
			var d wire.Done
			if wire.Decode(fr.data, &d) != nil {
				return ended(CodeBadFrame)
			}
			if p.made != len(p.calls) {
				return ended(CodeReplayDivergence)
			}
			r.timer.pause()
			r.takeDone(&d, &out)
			return out
		default:
			return ended(CodeBadFrame)
		}
	}
}
