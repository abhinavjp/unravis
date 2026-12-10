package blackbox

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	hoTestNonce  = "0123456789abcdef0123456789abcdef"
	hoTestUser   = "bb_reader_USER"
	hoTestSecret = "Pw-SECRET-123"
)

// fakeClient is one program that connects to the fake pipe: its process id and the conn the app would serve it on.
type fakeClient struct {
	came bool // a client that connected and left: Accept answers errHandoverRetry for it
	pid  uint32
	conn net.Conn // the app's end
}

// fakeHandoverListener plays the single pipe instance: it accepts the scripted clients one after the other.
type fakeHandoverListener struct {
	mu                       sync.Mutex
	clients                  []fakeClient
	next                     int
	cur                      fakeClient
	rejected, conns, closeds int
}

func (l *fakeHandoverListener) Accept(ctx context.Context) (uint32, error) {
	l.mu.Lock()
	if l.next >= len(l.clients) {
		l.mu.Unlock()
		<-ctx.Done()
		return 0, ctx.Err()
	}
	l.cur = l.clients[l.next]
	l.next++
	l.mu.Unlock()
	if l.cur.came {
		return 0, errHandoverRetry
	}
	return l.cur.pid, nil
}

func (l *fakeHandoverListener) Reject() {
	l.mu.Lock()
	l.rejected++
	l.mu.Unlock()
}

func (l *fakeHandoverListener) Conn() (handoverConn, error) {
	l.mu.Lock()
	l.conns++
	l.mu.Unlock()
	return l.cur.conn, nil
}

func (l *fakeHandoverListener) Close() error {
	l.mu.Lock()
	l.closeds++
	l.mu.Unlock()
	return nil
}

func sameSession(uint32) (uint32, error) { return 1, nil }

func hoDoc(t *testing.T) []byte {
	t.Helper()
	doc, err := handoverDocument(hoTestNonce, HandoverLogin{Kind: HandoverMongo, User: hoTestUser, Password: hoTestSecret})
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// helperSide is the program that connects: it says what it is told to say, then returns everything the app wrote back.
func helperSide(c net.Conn, say string) <-chan string {
	got := make(chan string, 1)
	go func() {
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		if say != "" {
			_, _ = io.WriteString(c, say)
		}
		b, _ := io.ReadAll(c)
		got <- string(b)
	}()
	return got
}

func TestServeHandoverWritesTheLoginOnlyAfterTheRightProgramSaysTheNonce(t *testing.T) {
	appEnd, helperEnd := net.Pipe()
	l := &fakeHandoverListener{clients: []fakeClient{{pid: 4242, conn: appEnd}}}
	got := helperSide(helperEnd, hoTestNonce+"\n")
	if err := serveHandover(t.Context(), l, 4242, sameSession, 1, hoTestNonce, hoDoc(t), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	doc := <-got
	if !strings.Contains(doc, `"password":"`+hoTestSecret+`"`) || !strings.Contains(doc, `"nonce":"`+hoTestNonce+`"`) || !strings.Contains(doc, `"kind":"mongo"`) {
		t.Errorf("the helper was sent %q", doc)
	}
	if l.closeds != 1 || l.conns != 1 || l.rejected != 0 {
		t.Errorf("closed %d, conns %d, rejected %d: the pipe must close after its one use", l.closeds, l.conns, l.rejected)
	}
}

func TestServeHandoverDropsTheWrongProgramUnreadAndWaitsForTheRightOne(t *testing.T) {
	strangerApp, strangerHelper := net.Pipe()
	rightApp, rightHelper := net.Pipe()
	l := &fakeHandoverListener{clients: []fakeClient{{pid: 999, conn: strangerApp}, {pid: 4242, conn: rightApp}}}
	stranger := helperSide(strangerHelper, "")
	right := helperSide(rightHelper, hoTestNonce+"\n")
	if err := serveHandover(t.Context(), l, 4242, sameSession, 1, hoTestNonce, hoDoc(t), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if l.rejected != 1 || l.conns != 1 {
		t.Errorf("rejected %d, conns %d: the stranger must be dropped without a conn", l.rejected, l.conns)
	}
	if !strings.Contains(<-right, hoTestSecret) {
		t.Error("the right program got nothing")
	}
	_ = strangerApp.Close()
	if s := <-stranger; s != "" {
		t.Errorf("the wrong program was sent %q", s)
	}
}

func TestServeHandoverDropsAProgramInAnotherSession(t *testing.T) {
	app, _ := net.Pipe()
	l := &fakeHandoverListener{clients: []fakeClient{{pid: 4242, conn: app}}}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	other := func(uint32) (uint32, error) { return 7, nil }
	err := serveHandover(ctx, l, 4242, other, 1, hoTestNonce, hoDoc(t), 5*time.Second)
	if !errors.Is(err, context.DeadlineExceeded) || l.rejected != 1 || l.conns != 0 {
		t.Errorf("err %v, rejected %d, conns %d", err, l.rejected, l.conns)
	}
}

func TestServeHandoverWritesNothingForAWrongNonce(t *testing.T) {
	for name, say := range map[string]string{
		"wrong word": strings.Repeat("f", 32) + "\n",
		"too long":   hoTestNonce + "00\n",
		"too short":  hoTestNonce[:30] + "\n",
		"no newline": hoTestNonce,
	} {
		t.Run(name, func(t *testing.T) {
			appEnd, helperEnd := net.Pipe()
			l := &fakeHandoverListener{clients: []fakeClient{{pid: 4242, conn: appEnd}}}
			got := helperSide(helperEnd, say)
			err := serveHandover(t.Context(), l, 4242, sameSession, 1, hoTestNonce, hoDoc(t), 300*time.Millisecond)
			if err == nil {
				t.Fatal("a wrong word was accepted")
			}
			if s := <-got; s != "" {
				t.Errorf("the app wrote %q before the word was right", s)
			}
			if l.closeds != 1 {
				t.Errorf("closed %d", l.closeds)
			}
		})
	}
}

func TestServeHandoverGivesUpWhenNobodyConnects(t *testing.T) {
	l := &fakeHandoverListener{}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := serveHandover(ctx, l, 4242, sameSession, 1, hoTestNonce, hoDoc(t), time.Second); err == nil || l.closeds != 1 {
		t.Errorf("err %v closed %d", err, l.closeds)
	}
}

func TestHandoverDocumentFieldsAndCap(t *testing.T) {
	doc := string(hoDoc(t))
	for _, want := range []string{`"nonce":`, `"v":1`, `"kind":"mongo"`, `"user":`, `"password":`} {
		if !strings.Contains(doc, want) {
			t.Errorf("%s is missing from the message", want)
		}
	}
	if _, err := handoverDocument(hoTestNonce, HandoverLogin{Kind: HandoverRedis, Password: strings.Repeat("x", HandoverMaxBytes)}); err == nil {
		t.Error("a message over the cap was made")
	}
	if _, err := handoverDocument(hoTestNonce, HandoverLogin{Kind: "sql"}); err == nil {
		t.Error("a kind other than mongo or redis was made")
	}
}

func TestHandoverAccessListHasExactlyThePersonAdministratorsAndSystem(t *testing.T) {
	sddl := handoverSDDL("S-1-5-21-1-2-3-1001")
	if n := strings.Count(sddl, "(A;"); n != 3 || strings.Count(sddl, ";;;") != 3 {
		t.Errorf("entries in %s", sddl)
	}
	for _, sid := range []string{"S-1-5-21-1-2-3-1001", "BA", "SY"} {
		if !strings.Contains(sddl, ";;;"+sid+")") {
			t.Errorf("%s is not in %s", sid, sddl)
		}
	}
	if !strings.HasPrefix(sddl, "D:P") {
		t.Errorf("the list is not protected from inheritance: %s", sddl)
	}
}

func TestHandoverNameShapeAndNonceAreRandomPerCall(t *testing.T) {
	a, errA := newNonce()
	b, errB := newNonce()
	if errA != nil || errB != nil || a == b || len(a) != 32 {
		t.Fatalf("%q %q %v %v", a, b, errA, errB)
	}
	if !handoverNameOK(HandoverPipePrefix+a) || handoverNameOK(HandoverPipePrefix+strings.ToUpper(a)) || handoverNameOK(HandoverPipePrefix+a[1:]) || handoverNameOK(`\\.\pipe\UnravisKeeper`) {
		t.Error("the name check is wrong")
	}
}

// fakePipe is a HandoverPipe that records the call and never touches Windows.
type fakePipe struct {
	name      string
	delivered bool
	served    int
	closed    bool
}

func (p *fakePipe) Name() string {
	return p.name
}

func (p *fakePipe) Serve(context.Context, uint32) error {
	p.served++
	p.delivered = true
	return nil
}

func (p *fakePipe) Delivered() bool {
	return p.delivered
}

func (p *fakePipe) Close() error {
	p.closed = true
	return nil
}

// fakeHandoverElev is a fakeElev that can serve a pipe, as the real elevator does after the helper has started.
type fakeHandoverElev struct {
	fakeElev
	pipeSeen HandoverPipe
}

func (f *fakeHandoverElev) RunHandover(ctx context.Context, exe string, args []string, p HandoverPipe) ([]byte, error) {
	f.pipeSeen = p
	_ = p.Serve(ctx, 1)
	return f.Run(ctx, exe, args, true)
}

func hoPC(f Elevator, p *fakePipe, mkErr error) *ThisPC {
	pc := sqlPC(&fakeElev{})
	pc.Elev = f
	pc.NewHandoverPipe = func(nonce string, l HandoverLogin) (HandoverPipe, error) {
		if mkErr != nil {
			return nil, mkErr
		}
		p.name = HandoverPipePrefix + strings.Repeat("a", 32)
		return p, nil
	}
	return pc
}

func TestSetMongoCredentialsPipeCarriesOnlyThePipeNameAndNonce(t *testing.T) {
	f := &fakeHandoverElev{fakeElev: fakeElev{answer: `{"ok":true,"databases":3}`}}
	p := &fakePipe{}
	n, delivered, err := hoPC(f, p, nil).SetMongoCredentialsPipe(t.Context(), hoTestUser, hoTestSecret, "localhost:27017", "ops", false, MongoTLS{})
	if err != nil || n != 3 || !delivered {
		t.Fatalf("n=%d delivered=%v err=%v", n, delivered, err)
	}
	if len(f.calls) != 1 || !f.calls[0].elevated || !p.closed || p.served != 1 {
		t.Fatalf("calls %+v, served %d, closed %v", f.calls, p.served, p.closed)
	}
	args := f.calls[0].args
	if !slices.Contains(args, "--app-pipe") || !slices.Contains(args, p.name) || !slices.Contains(args, "--handover-nonce") ||
		slices.Contains(args, "--secret-handover") || slices.Contains(args, "--keeper-pipe") || !slices.Contains(args, "--mongo-address") || !slices.Contains(args, "localhost:27017") {
		t.Errorf("args %q", args)
	}
	for _, a := range args {
		if strings.Contains(a, hoTestSecret) || strings.Contains(a, hoTestUser) {
			t.Errorf("argument %q holds the login", a)
		}
	}
}

func TestSetRedisPasswordPipeAndRefusalsBeforeAnyPrompt(t *testing.T) {
	f := &fakeHandoverElev{fakeElev: fakeElev{answer: `{"ok":true}`}}
	p := &fakePipe{}
	delivered, err := hoPC(f, p, nil).SetRedisPasswordPipe(t.Context(), "", hoTestSecret, RedisTLS{})
	if err != nil || !delivered || !slices.Contains(f.calls[0].args, "--app-pipe") || f.calls[0].args[0] != "set-redis-password" {
		t.Fatalf("delivered=%v err=%v calls=%+v", delivered, err, f.calls)
	}

	// The pipe cannot be made: no prompt, the one new reason.
	g := &fakeHandoverElev{fakeElev: fakeElev{answer: `{"ok":true}`}}
	_, err = hoPC(g, &fakePipe{}, errors.New("no pipe "+hoTestSecret)).SetRedisPasswordPipe(t.Context(), "", hoTestSecret, RedisTLS{})
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != ReasonHandoverFailed || len(g.calls) != 0 || strings.Contains(te.Message, hoTestSecret) {
		t.Errorf("err %v calls %d", err, len(g.calls))
	}

	// An elevator that cannot serve a pipe: the same, and nothing runs.
	plain := &fakeElev{answer: `{"ok":true}`}
	_, err = hoPC(plain, &fakePipe{}, nil).SetRedisPasswordPipe(t.Context(), "", hoTestSecret, RedisTLS{})
	if !errors.As(err, &te) || te.Reason != ReasonHandoverFailed || len(plain.calls) != 0 {
		t.Errorf("err %v calls %d", err, len(plain.calls))
	}
}

func TestSetMongoCredentialsPipeKeepsHelperFailureReasonAndAddressRules(t *testing.T) {
	f := &fakeHandoverElev{fakeElev: fakeElev{answer: `{"ok":false,"reason":"login-handover","message":"x"}`}}
	_, _, err := hoPC(f, &fakePipe{}, nil).SetMongoCredentialsPipe(t.Context(), hoTestUser, hoTestSecret, "localhost:27017", "", false, MongoTLS{})
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != "login-handover" {
		t.Errorf("err %v", err)
	}
	f2 := &fakeHandoverElev{fakeElev: fakeElev{answer: `{"ok":true}`}}
	_, _, err = hoPC(f2, &fakePipe{}, nil).SetMongoCredentialsPipe(t.Context(), hoTestUser, hoTestSecret, "user:pw@localhost:27017", "", false, MongoTLS{})
	if !errors.As(err, &te) || te.Reason != ReasonInvalid || len(f2.calls) != 0 {
		t.Errorf("err %v calls %d", err, len(f2.calls))
	}
}

func TestHandoverFailedHasWordsAndTheKeeperArgsAreUnchanged(t *testing.T) {
	what, next := FailureWords(ReasonHandoverFailed)
	if what != handoverFailedWhat || next == "" || what == GenericFailure {
		t.Errorf("%q %q", what, next)
	}
	got := HelperArgs(HelperRequest{Op: OpSetRedisPassword, RedisHandoverID: mongoTestID, RedisHandoverPipe: mongoTestPipe}, "")
	if !slices.Equal(got, []string{"set-redis-password", "--json", "--secret-handover", mongoTestID, "--keeper-pipe", mongoTestPipe}) {
		t.Errorf("keeper args changed: %q", got)
	}
}

func TestServeHandoverKeepsWaitingWhenAClientConnectsAndLeaves(t *testing.T) {
	// A same-user or administrator program that connects and closes at once must not end the hand-over.
	appEnd, helperEnd := net.Pipe()
	l := &fakeHandoverListener{clients: []fakeClient{{came: true}, {came: true}, {pid: 4242, conn: appEnd}}}
	got := helperSide(helperEnd, hoTestNonce+"\n")
	if err := serveHandover(t.Context(), l, 4242, sameSession, 1, hoTestNonce, hoDoc(t), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(<-got, hoTestSecret) {
		t.Error("the right program got nothing after the visitors left")
	}
	if l.rejected != 2 {
		t.Errorf("rejected %d, want the two visitors dropped", l.rejected)
	}
}
