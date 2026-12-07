package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/history"
)

// OPS-R4b-2: ops.read.

const systemSID = "S-1-5-18"

func opsHarness(t *testing.T, allow bool) *harness {
	t.Helper()
	pol := NewOpsPolicy(filepath.Join(t.TempDir(), "opspolicy.dat"), xorProtector{})
	return newHarnessWith(t, nil, func(b *Backend) {
		b.Policy = pol
		if allow {
			b.OpsCaller = func(*Call) error { return nil }
			b.OpsLogin = func(context.Context, audit.ConnectionInput) error { return nil }
		}
	})
}

// markLink saves a MongoDB link and marks it for ops, returning the saved record.
func markLink(t *testing.T, h *harness, ops ...string) history.Recent {
	t.Helper()
	rec, err := NewMongoStore(h.client).Remember("Audit prod", withPassword(mongoLink, mongoSecret), "events", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.backend.Policy.Mark(OpsMark{LinkID: rec.ID, Fingerprint: LinkFingerprint(rec), Database: "markeddb", Collection: "markedcoll", Ops: ops}); err != nil {
		t.Fatal(err)
	}
	return rec
}

func withPassword(in audit.ConnectionInput, pw string) audit.ConnectionInput {
	in.Password = pw
	return in
}

func opsRead(ctx context.Context, c *Client, id, op string, in OpsReadInput) ([]byte, error) {
	rc, err := c.Open(ctx, OpOpsRead, OpsReadArgs{ID: id, Op: op, Input: in}, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

func TestOpsReadServesOnlyAMarkedSourceAndOp(t *testing.T) {
	h := opsHarness(t, true)
	ctx := context.Background()
	rec := markLink(t, h, "analyze")

	raw, err := opsRead(ctx, h.sys(), rec.ID, "analyze", OpsReadInput{})
	if err != nil {
		t.Fatalf("a marked op must be served: %v", err)
	}
	if !json.Valid(raw) {
		t.Fatalf("answer is not JSON: %q", raw)
	}
	repos := h.hosted.repos()
	if len(repos) != 1 || repos[0].password() != mongoSecret {
		t.Fatalf("the keeper must open the marked source with the stored password (%d repos)", len(repos))
	}
	if src := repos[0].sources; len(src) != 1 || src[0].Database != "markeddb" || src[0].Collection != "markedcoll" || src[0].ID != opsReadSourceID {
		t.Fatalf("the source must be the mark's database and collection under the keeper's own id: %+v", src)
	}
	if repos[0].closed != 1 {
		t.Fatalf("the repository must be closed after the call (closed %d)", repos[0].closed)
	}

	// An op the mark does not allow, an unknown op, an unknown link, and a link that is not marked: the same bare refusal.
	other, err := NewMongoStore(h.client).Remember("Other", withPassword(audit.ConnectionInput{URI: "mongodb://other.example.test:27017", Username: "reader", AuthSource: "admin", TLSMode: "system"}, mongoSecret), "events", true)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]string{
		"op not marked":   {rec.ID, "requests"},
		"unknown op":      {rec.ID, "find"},
		"link not marked": {other.ID, "analyze"},
		"unknown link":    {"nope", "analyze"},
	} {
		if _, err := opsRead(ctx, h.sys(), c[0], c[1], OpsReadInput{}); wireCode(err) != CodeRefused {
			t.Errorf("%s: want refused, got %v", name, err)
		}
	}
	if n := len(h.hosted.repos()); n != 1 {
		t.Fatalf("a refused read opened a repository (%d)", n)
	}
	h.noSecrets()
}

func TestOpsReadRefusesAStaleMarkAndAnUnreadablePolicy(t *testing.T) {
	h := opsHarness(t, true)
	ctx := context.Background()
	rec := markLink(t, h, "analyze")
	// The saved link is deleted and saved again with another address: it has a new id, and the old id has no link.
	if err := NewMongoStore(h.client).Delete(rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := opsRead(ctx, h.sys(), rec.ID, "analyze", OpsReadInput{}); wireCode(err) != CodeRefused {
		t.Fatalf("a deleted link: %v", err)
	}
	// The policy file is damaged: nothing is served, and the answer says the policy is unavailable.
	rec2, err := NewMongoStore(h.client).Remember("Again", withPassword(mongoLink, mongoSecret), "events", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.backend.Policy.Mark(OpsMark{LinkID: rec2.ID, Fingerprint: LinkFingerprint(rec2), Database: "d", Collection: "c", Ops: []string{"analyze"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := opsRead(ctx, h.sys(), rec2.ID, "analyze", OpsReadInput{}); err != nil {
		t.Fatalf("marked again: %v", err)
	}
	if err := os.WriteFile(h.backend.Policy.path, []byte("not sealed at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := opsRead(ctx, h.sys(), rec2.ID, "analyze", OpsReadInput{}); wireCode(err) != CodeUnavailable {
		t.Fatalf("a damaged policy must serve nothing: %v", err)
	}
}

func TestOpsReadWithoutACallerCheckServesNobody(t *testing.T) {
	h := opsHarness(t, false)
	rec := markLink(t, h, "analyze")
	if _, err := opsRead(context.Background(), h.sys(), rec.ID, "analyze", OpsReadInput{}); wireCode(err) != CodeRefused {
		t.Fatalf("no caller check installed: %v", err)
	}
	if n := len(h.hosted.repos()); n != 0 {
		t.Fatalf("opened %d repositories", n)
	}
}

func TestOpsReadRefusesBreakdownsThatListPeopleAndBadInput(t *testing.T) {
	h := opsHarness(t, true)
	ctx := context.Background()
	rec := markLink(t, h, "breakdown", "requests")
	for _, dim := range []string{audit.BreakdownUserID, audit.BreakdownUserIP, audit.BreakdownUserAgent, audit.BreakdownUIVersion, "", "nonsense"} {
		if _, err := opsRead(ctx, h.sys(), rec.ID, "breakdown", OpsReadInput{Dim: dim}); wireCode(err) != CodeInvalid {
			t.Errorf("dim %q: want invalid, got %v", dim, err)
		}
	}
	if _, err := opsRead(ctx, h.sys(), rec.ID, "requests", OpsReadInput{Limit: opsReadMaxLimit + 1}); wireCode(err) != CodeInvalid {
		t.Errorf("a limit past the cap: %v", err)
	}
	// A field the keeper does not know is refused by the strict decoder, so a caller cannot slip in a source id or a query.
	rc, err := h.sys().Open(ctx, OpOpsRead, map[string]any{"id": rec.ID, "op": "requests", "input": map[string]any{"sourceIds": []string{"x"}}}, nil)
	if err == nil {
		_ = rc.Close()
		t.Fatal("an unknown input field was accepted")
	}
}

func TestOpsReadErrorsNeverCarryTheStoredPassword(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	h.hosted.set("error", 0)
	_, err := opsRead(context.Background(), h.sys(), rec.ID, "analyze", OpsReadInput{})
	if err == nil || strings.Contains(err.Error(), mongoSecret) {
		t.Fatalf("error = %v", err)
	}
	h.noSecrets()
}

func TestOpsReadIsTheOnlyKeeperOpSystemMayCallBesidesPingAndStatus(t *testing.T) {
	h := opsHarness(t, true)
	ctx := context.Background()
	rec := markLink(t, h, "analyze")
	sys := NewClient(h.server.slotDialer(h.l, Caller{SID: systemSID, Name: `NT AUTHORITY\SYSTEM`, PID: 4, Session: 0, Elevated: true}))
	if _, err := opsRead(ctx, sys, rec.ID, "analyze", OpsReadInput{}); err != nil {
		t.Fatalf("SYSTEM must be able to use ops.read: %v", err)
	}
	// Every registered operation except ping, status and ops.read is refused for SYSTEM (the rate limit is lifted so the loop reaches each one).
	big := map[string]int{}
	for class := range DefaultLimits {
		big[class] = 100000
	}
	h.server.limit = NewRateLimiter(big, time.Minute)
	if len(h.server.ops) < 5 {
		t.Fatalf("only %d ops registered", len(h.server.ops))
	}
	for op := range h.server.ops {
		if op == OpPing || op == OpStatus || op == OpOpsRead {
			continue
		}
		if err := sys.Call(ctx, op, struct{}{}, nil); wireCode(err) != CodeRefused {
			t.Errorf("%s as SYSTEM: want refused, got %v", op, err)
		}
	}
}

// A caller that is not SYSTEM is refused before it can take a place in the ops queue, so it cannot keep the reader out by holding its pipe.
func TestOpsReadRefusedCallerDoesNotBlockTheReader(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	ctx := context.Background()
	person := NewClient(h.server.slotDialer(h.l, Caller{SID: "S-1-5-21-1-2-3-1001", Name: `PC\bob`, PID: 4321, Session: 1}))
	var held []io.ReadCloser
	for i := 0; i < 4; i++ {
		rc, err := person.Open(ctx, OpOpsRead, OpsReadArgs{ID: rec.ID, Op: "analyze"}, nil)
		if err == nil {
			held = append(held, rc) // never read: its pipe stays open
		} else if wireCode(err) != CodeRefused && wireCode(err) != CodeRateLimited {
			t.Fatalf("a person's ops.read: want refused, got %v", err)
		}
	}
	defer func() {
		for _, rc := range held {
			_ = rc.Close()
		}
	}()
	start := time.Now()
	if _, err := opsRead(ctx, h.sys(), rec.ID, "analyze", OpsReadInput{}); err != nil {
		t.Fatalf("the reader was blocked: %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("the reader waited %v behind a refused caller", time.Since(start))
	}
}

func TestOpsReadHasItsOwnQueue(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	h.hosted.gate = make(chan struct{})
	ctx := context.Background()
	var wg sync.WaitGroup
	results := make(chan error, 3)
	call := func() {
		defer wg.Done()
		_, err := opsRead(ctx, h.sys(), rec.ID, "analyze", OpsReadInput{})
		results <- err
	}
	wg.Add(1)
	go call() // runs and waits on the gate
	waitFor(t, "the first read to start", func() bool { return h.hosted.started.Load() == 1 })
	wg.Add(1)
	go call() // waits for the run slot
	time.Sleep(200 * time.Millisecond)
	// A third is refused at once as busy; audit reads are not held up by it.
	if _, err := opsRead(ctx, h.sys(), rec.ID, "analyze", OpsReadInput{}); wireCode(err) != CodeBusy {
		t.Fatalf("third read: want busy, got %v", err)
	}
	close(h.hosted.gate)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Errorf("a queued read failed: %v", err)
		}
	}
}

func TestOpsProjectDropsPeopleIDsAndURLs(t *testing.T) {
	uid := 42
	in := audit.Page{Rows: []audit.RequestRecord{{
		ID: "a1", Controller: "Pay", Action: "Run", URL: "/api/pay/run?token=SECRET&x=1#frag", UserID: &uid, UserIP: "10.1.2.3",
		UserAgent: "Mozilla", UIVersion: "9.9", Status: "200",
	}}}
	raw, err := opsProject(in)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, bad := range []string{"SECRET", "10.1.2.3", "Mozilla", "9.9", `"userId"`, "frag", "x=1", "/api/pay", `"a1"`, `"url"`, `"id"`} {
		if strings.Contains(s, bad) {
			t.Errorf("projection kept %q: %s", bad, s)
		}
	}
	if !strings.Contains(s, `"Run"`) || !strings.Contains(s, `"Pay"`) {
		t.Errorf("projection lost the fields it should keep: %s", s)
	}
	// A source's own error text and a provider's warnings never leave either.
	a, _ := opsProject(audit.Analysis{Warnings: []string{"driver said password=hunter2"}, Sources: []audit.SourceResult{{SourceID: "s", Error: "connect mongo01:27017 failed"}}})
	if strings.Contains(string(a), "hunter2") || strings.Contains(string(a), "mongo01") {
		t.Errorf("free text from the source or driver got through: %s", a)
	}
}

// A field that is not on the row allow-list never leaves, whatever it is called.
func TestOpsRowsKeepOnlyListedFields(t *testing.T) {
	rows := opsRows([]any{map[string]any{"controller": "Pay", "newSecretField": "x", "recordId": "r1", "durationMs": 5.0}, "not a row"})
	if len(rows) != 1 {
		t.Fatalf("rows = %v", rows)
	}
	m := rows[0].(map[string]any)
	if len(m) != 2 || m["controller"] != "Pay" || m["durationMs"] != 5.0 {
		t.Fatalf("row = %v", m)
	}
}

// Breakdown and coverage rows have their own shape: the request-row allow-list must not empty them.
func TestOpsProjectKeepsBreakdownAndCoverageRows(t *testing.T) {
	raw, err := opsProject(audit.Breakdown{Dim: "statusCode", Rows: []audit.BreakdownRow{{Value: "200", Count: 7, Count4xx: 1}}, Total: 7})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"value":"200"`) || !strings.Contains(string(raw), `"count":7`) {
		t.Errorf("breakdown rows were emptied: %s", raw)
	}
	g := map[string]any{"rows": []any{map[string]any{"kind": "sync", "day": "2026-12-01", "docs": 5.0, "userIp": "10.0.0.1"}}}
	b, _ := json.Marshal(g)
	var back any
	_ = json.Unmarshal(b, &back)
	out, _ := json.Marshal(opsScrub(back, false))
	if !strings.Contains(string(out), `"day":"2026-12-01"`) || strings.Contains(string(out), "10.0.0.1") {
		t.Errorf("coverage-shaped rows: %s", out)
	}
}

func TestOpsReadAnswerCapIsEnforced(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	old := opsReadAnswerCap
	opsReadAnswerCap = 64
	t.Cleanup(func() { opsReadAnswerCap = old })
	_, err := opsRead(context.Background(), h.sys(), rec.ID, "analyze", OpsReadInput{})
	if !errors.Is(auditErr(err), audit.ErrLimit) {
		t.Fatalf("an answer past the cap must be refused as a limit: %v", err)
	}
}

func TestOpsReadRefusesALoginThatCanWriteOrCannotBeChecked(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	ctx := context.Background()
	seen := ""
	h.backend.OpsLogin = func(_ context.Context, in audit.ConnectionInput) error {
		seen = in.Password
		return errors.New("the saved login can do more than read")
	}
	if _, err := opsRead(ctx, h.sys(), rec.ID, "analyze", OpsReadInput{}); wireCode(err) != CodeRefused {
		t.Fatalf("a login that can write: %v", err)
	}
	if seen != mongoSecret {
		t.Fatal("the check must run on the stored login")
	}
	if n := len(h.hosted.repos()); n != 0 {
		t.Fatalf("a refused login opened %d repositories", n)
	}
	h.backend.OpsLogin = nil
	if _, err := opsRead(ctx, h.sys(), rec.ID, "analyze", OpsReadInput{}); wireCode(err) != CodeRefused {
		t.Fatalf("no login check installed: %v", err)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestOpsReadLogsStartBeforeTheReadAndSharesTheRequestID(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	ctx := context.Background()
	h.hosted.gate = make(chan struct{})
	done := make(chan error, 1)
	go func() {
		rc, err := h.sys().Open(ctx, OpOpsRead, OpsReadArgs{ID: rec.ID, Op: "analyze", ReqID: "req-abcdef12"}, nil)
		if err == nil {
			_, _ = io.ReadAll(rc)
			_ = rc.Close()
		}
		done <- err
	}()
	waitFor(t, "the read to start", func() bool { return h.hosted.started.Load() == 1 })
	// The read is running: its start line is already in the log, and the final line is not yet.
	if log := h.log.String(); !strings.Contains(log, `"outcome":"start"`) || !strings.Contains(log, `"reqId":"req-abcdef12"`) || opsLogLines(log, "ok") != 0 {
		t.Fatalf("log while reading: %s", log)
	}
	close(h.hosted.gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the final line", func() bool { return opsLogLines(h.log.String(), "ok") == 1 })
	if strings.Count(h.log.String(), `"reqId":"req-abcdef12"`) != 2 {
		t.Fatalf("both lines must carry the request id: %s", h.log.String())
	}
	if _, err := opsReadWithID(ctx, h.sys(), rec.ID, "Bad Id!"); wireCode(err) != CodeInvalid {
		t.Fatalf("a bad request id: %v", err)
	}
}

func opsReadWithID(ctx context.Context, c *Client, id, req string) ([]byte, error) {
	rc, err := c.Open(ctx, OpOpsRead, OpsReadArgs{ID: id, Op: "analyze", ReqID: req}, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	return io.ReadAll(rc)
}

func TestOpsReadDoesNotReadWhenItCannotWriteItsLog(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	h.server.log = NewAuditWriter(failingWriter{})
	if _, err := opsRead(context.Background(), h.sys(), rec.ID, "analyze", OpsReadInput{}); wireCode(err) != CodeUnavailable {
		t.Fatalf("a log that cannot be written: %v", err)
	}
	if n := len(h.hosted.repos()); n != 0 {
		t.Fatalf("the keeper read (%d repositories) without a log line", n)
	}
	// Other operations carry on: only the ops read is fail-closed.
	if err := h.client.Ping(context.Background()); err != nil {
		t.Fatalf("ping with a broken log: %v", err)
	}
}

func TestOpsReadRefusalReasonIsInTheLogOnly(t *testing.T) {
	h := opsHarness(t, true)
	rec := markLink(t, h, "analyze")
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := opsRead(ctx, h.sys(), rec.ID, "requests", OpsReadInput{}); wireCode(err) != CodeRefused {
			t.Fatal(err)
		}
	}
	log := h.log.String()
	if !strings.Contains(log, "is not marked") || !strings.Contains(log, `"reason"`) {
		t.Fatalf("the reason must be in the keeper log: %s", log)
	}
	if strings.Contains(h.wire.String(), "is not marked") {
		t.Fatal("the reason reached the caller")
	}
	// Every ops read carries a request id, so each refusal is its own line (the rate limit keeps them to 12 a minute).
	if n := opsLogLines(log, "refused"); n != 5 {
		t.Fatalf("five refusals with request ids must be five lines, got %d", n)
	}
}

// opsLogLines counts the ops.read lines of a log with the outcome.
func opsLogLines(log, outcome string) int {
	n := 0
	for _, l := range strings.Split(log, "\n") {
		if strings.Contains(l, `"op":"ops.read"`) && strings.Contains(l, `"outcome":"`+outcome+`"`) {
			n++
		}
	}
	return n
}

// sys is a client whose pipe peer is SYSTEM: ops.read answers no one else.
func (h *harness) sys() *Client {
	return NewClient(h.server.slotDialer(h.l, Caller{SID: systemSID, Name: `NT AUTHORITY\SYSTEM`, PID: 4, Session: 0, Elevated: true}))
}

func TestOpsScrubbedDropsCollectionNamesFromAConnectionError(t *testing.T) {
	err := opsScrubbed(&audit.ConnectionError{Stage: "collection", Code: "missing", Message: "no such collection", Collections: []string{"payroll_secret"}}, nil)
	var ce *audit.ConnectionError
	if !errors.As(err, &ce) || len(ce.Collections) != 0 || ce.Stage != "collection" {
		t.Fatalf("err = %#v", err)
	}
}

func TestAuditLogKeepsALongRequestIDAndStripsInvisibleCharacters(t *testing.T) {
	var buf strings.Builder
	l := NewAuditWriter(&buf)
	id := "req-" + strings.Repeat("a", 50)
	if err := l.Try(AuditEntry{Op: OpOpsRead, Outcome: "start", ReqID: id, Reason: "bad\u202e\u200bname\u0085end"}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `"reqId":"`+id+`"`) {
		t.Errorf("a valid 54-character request id was cut: %s", out)
	}
	for _, bad := range []string{"\u202e", "\u200b", "\u0085", "\xc2\x85"} {
		if strings.Contains(out, bad) {
			t.Errorf("invisible character %q reached the log: %s", bad, out)
		}
	}
}

// A refusal that carries a request id is written line by line (the reader's log is matched against it); one without folds.
func TestOpsReadRefusalWithARequestIDIsNotFolded(t *testing.T) {
	var buf strings.Builder
	l := NewAuditWriter(&buf)
	for i := 0; i < 3; i++ {
		l.Write(AuditEntry{SID: systemSID, PID: 4, Op: OpOpsRead, Outcome: CodeRefused, ReqID: "req-abcdef12", Reason: "not marked"})
	}
	if n := strings.Count(buf.String(), `"reqId":"req-abcdef12"`); n != 3 {
		t.Fatalf("refusals with a request id: want 3 lines, got %d: %s", n, buf.String())
	}
}
