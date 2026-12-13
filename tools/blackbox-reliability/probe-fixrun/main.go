//go:build windows && blackboxproof

package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/server"
)

type probeAnswer struct {
	HTTPStatus int             `json:"httpStatus"`
	Body       json.RawMessage `json:"body"`
}

type probeResult struct {
	Answers []probeAnswer `json:"answers"`
	Prompts int           `json:"prompts"`
	Audit   []string      `json:"audit"`
	Pin     string        `json:"pin"`
}

type fixRequest struct {
	Action string `json:"action"`
	Port   int    `json:"port"`
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// memBlackboxStore is an in-memory server.BlackboxStore so the probe never touches %APPDATA%.
type memBlackboxStore struct{}

func (memBlackboxStore) List() ([]bbsaved.Entry, error) { return nil, nil }
func (memBlackboxStore) Get(string) (bbsaved.Entry, error) {
	return bbsaved.Entry{}, errors.New("not found")
}
func (memBlackboxStore) Find(string, string, string) (bbsaved.Entry, bool) {
	return bbsaved.Entry{}, false
}
func (memBlackboxStore) Add(bbsaved.AddInput) (bbsaved.Entry, error) {
	return bbsaved.Entry{}, errors.New("read-only proof store")
}
func (memBlackboxStore) SetThisPC(string, bool) error { return errors.New("read-only proof store") }
func (memBlackboxStore) SetKey(string, string) error  { return errors.New("read-only proof store") }
func (memBlackboxStore) SetRecorder(string, string, string) error {
	return errors.New("read-only proof store")
}
func (memBlackboxStore) Remove(string) error        { return errors.New("read-only proof store") }
func (memBlackboxStore) Key(string) (string, error) { return "", errors.New("not found") }

func checkHostedGuard() error {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return errors.New("refusing to run: GITHUB_ACTIONS must be true")
	}
	if os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		return errors.New("refusing to run: RUNNER_ENVIRONMENT must be github-hosted")
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("refusing to run: process token is not elevated")
	}
	return nil
}

func fileSHA256Hex(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // proof probe run only on disposable github-hosted VMs with an explicit --pin-of path
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func newRandomToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func postFix(client *http.Client, baseURL, token, action string, port int) (probeAnswer, error) {
	payload, err := json.Marshal(fixRequest{Action: action, Port: port})
	if err != nil {
		return probeAnswer{}, err
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/blackbox/this-pc/doctor/fix", bytes.NewReader(payload))
	if err != nil {
		return probeAnswer{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Audit-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		return probeAnswer{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return probeAnswer{}, err
	}
	raw := json.RawMessage(bytes.TrimSpace(body))
	if !json.Valid(raw) {
		quoted, mErr := json.Marshal(string(body))
		if mErr != nil {
			return probeAnswer{}, mErr
		}
		raw = quoted
	}
	return probeAnswer{
		HTTPStatus: resp.StatusCode,
		Body:       raw,
	}, nil
}

// Diagnostic proof probe for the hosted windows-2022 reliability harness, never shipped.
func main() {
	if err := checkHostedGuard(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}

	var (
		program            string
		action             string
		answerStr          string
		outPath            string
		pinOf              string
		port               int
		repeatAfterDecline bool
	)
	flag.StringVar(&program, "program", "", "path to unravis-blackbox.exe")
	flag.StringVar(&action, "action", "", "fix action id")
	flag.StringVar(&answerStr, "answer", "", "scripted prompt answer: approve or decline")
	flag.StringVar(&outPath, "out", "", "path to write result JSON")
	flag.StringVar(&pinOf, "pin-of", "none", "exe path to pin via blackbox.PinnedHelperSHA256, or none")
	flag.IntVar(&port, "port", 0, "optional SQL port argument")
	flag.BoolVar(&repeatAfterDecline, "repeat-after-decline", false, "repeat the POST immediately after a decline answer")
	flag.Parse()

	if program == "" || action == "" || answerStr == "" || outPath == "" {
		fmt.Fprintln(os.Stderr, "usage: probe-fixrun --program <exe> --action <id> --answer approve|decline --out <result.json> [--pin-of <exe>|none] [--port N] [--repeat-after-decline]")
		os.Exit(2)
	}

	var answer blackbox.ProofAnswer
	switch answerStr {
	case "approve":
		answer = blackbox.ProofApprove
	case "decline":
		answer = blackbox.ProofDecline
	default:
		fmt.Fprintf(os.Stderr, "invalid --answer %q: must be approve or decline\n", answerStr)
		os.Exit(2)
	}

	prevPin := blackbox.PinnedHelperSHA256
	defer func() { blackbox.PinnedHelperSHA256 = prevPin }()
	pinHex := ""
	if pinOf != "" && pinOf != "none" {
		sum, err := fileSHA256Hex(pinOf)
		if err != nil {
			fmt.Fprintf(os.Stderr, "pin-of hash error: %v\n", err)
			os.Exit(1)
		}
		pinHex = sum
	}
	blackbox.PinnedHelperSHA256 = pinHex

	prompts, restore := blackbox.SetProofPromptAnswer(answer)
	defer restore()

	token, err := newRandomToken()
	if err != nil {
		fmt.Fprintf(os.Stderr, "token generation error: %v\n", err)
		os.Exit(1)
	}

	var logBuf syncBuffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))

	deps := server.BlackboxDeps{
		Store: memBlackboxStore{},
		Scan: func() (blackbox.LocalFound, error) {
			return blackbox.ScanThisPC(blackbox.WinService{}, blackbox.OSEnv{}, blackbox.LoadConfig)
		},
		ThisPC:         &blackbox.ThisPC{Elev: blackbox.OSElevator{Timeout: 5 * time.Minute}, Program: program, Guard: blackbox.GuardHelper},
		ProgramVersion: (&blackbox.ProgramVersioner{Elev: blackbox.OSElevator{}, Program: program, Guard: blackbox.GuardHelper}).Version,
		SQLStatus:      (&blackbox.SQLStatusAsker{Elev: blackbox.OSElevator{}, Program: program, Guard: blackbox.GuardHelper}).SQLStatus,
		Doctor:         (&blackbox.DoctorAsker{Elev: blackbox.OSElevator{}, Program: program, Guard: blackbox.GuardHelper}).Doctor,
		RedisStatus:    (&blackbox.RedisStatusAsker{Elev: blackbox.OSElevator{}, Program: program, Guard: blackbox.GuardHelper}).RedisStatus,
		MongoStatus:    (&blackbox.MongoStatusAsker{Elev: blackbox.OSElevator{}, Program: program, Guard: blackbox.GuardHelper}).MongoStatus,
	}

	handler := server.New(nil, nil, token, false, server.WithBlackbox(deps), server.WithLogger(logger))
	ts := httptest.NewServer(handler)
	defer ts.Close()

	client := ts.Client()
	answers := make([]probeAnswer, 0, 2)
	first, err := postFix(client, ts.URL, token, action, port)
	if err != nil {
		fmt.Fprintf(os.Stderr, "POST fix error: %v\n", err)
		os.Exit(1)
	}
	answers = append(answers, first)

	if repeatAfterDecline && answer == blackbox.ProofDecline {
		second, err := postFix(client, ts.URL, token, action, port)
		if err != nil {
			fmt.Fprintf(os.Stderr, "repeat POST fix error: %v\n", err)
			os.Exit(1)
		}
		answers = append(answers, second)
	}

	audit := []string{}
	for _, line := range strings.Split(logBuf.String(), "\n") {
		if strings.Contains(line, "blackbox_doctor_fix") {
			audit = append(audit, line)
		}
	}

	res := probeResult{
		Answers: answers,
		Prompts: prompts(),
		Audit:   audit,
		Pin:     pinHex,
	}
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal result error: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(outPath, append(data, '\n'), 0o600); err != nil { //nolint:gosec // proof probe writes its result JSON to the caller-specified --out path on a disposable github-hosted VM
		fmt.Fprintf(os.Stderr, "write result error: %v\n", err)
		os.Exit(1)
	}
}
