package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/server"
)

// wireBlackbox attaches the Blackbox pages. Demo mode gets the in-memory world
// (nine Blackboxes, a pretend this PC) and touches nothing real. Live mode gets
// the sealed list of Blackboxes, the real service scan and, when
// unravis-blackbox.exe sits next to this program, the elevated helper and the pack
// builder. A list that cannot be opened leaves the pages off with a log line; it
// never stops Unravis from starting.
//
// kept is the key keeper's Blackbox list in the shared layout (P14): the read keys stay in the keeper, which does the keyed reads. Nil means
// the per-user sealed list, as before. The glancer is what the tray reads (nil in demo mode or when the list is off).
func wireBlackbox(demo bool, cfg demoSettings, getenv func(string) string, kept server.BlackboxStore) ([]server.Option, *server.BlackboxGlancer) {
	if demo {
		return []server.Option{server.WithBlackboxDemo(cfg.now), server.WithUpdateCheckDemo()}, nil
	}
	var saved server.BlackboxStore = kept
	if saved == nil {
		list, err := bbsaved.NewDefault(getenv)
		if err != nil {
			log.Printf("Blackbox list unavailable: %v", err)
			return nil, nil
		}
		saved = list
	}
	deps := server.BlackboxDeps{
		Store: saved,
		Scan: func() (blackbox.LocalFound, error) {
			return blackbox.ScanThisPC(blackbox.WinService{}, blackbox.OSEnv{}, blackbox.LoadConfig)
		},
		// What the person set up (SQL server and login name, Mongo user; never a password), sealed for this user, so the status screen can show it.
		SetupRecordPath: server.DefaultBlackboxSetupPath(getenv),
	}
	var dirs []string
	if exe, exeErr := os.Executable(); exeErr == nil {
		dir := filepath.Dir(exe)
		dirs = []string{dir, filepath.Join(dir, "blackbox")}
	}
	if program, ok := blackbox.FindProgram(dirs...); ok {
		deps.Program = program
		deps.ThisPC = &blackbox.ThisPC{Elev: blackbox.OSElevator{Timeout: 5 * time.Minute}, Program: program.Path, Guard: blackbox.GuardHelper}
		// The version of the shipped program, asked once per file, so the status
		// can offer "Update the recorder" when the installed one is older.
		pv := &blackbox.ProgramVersioner{Elev: blackbox.OSElevator{}, Program: program.Path, Guard: blackbox.GuardHelper}
		deps.ProgramVersion = pv.Version
		deps.SQLStatus = (&blackbox.SQLStatusAsker{Elev: blackbox.OSElevator{}, Program: program.Path, Guard: blackbox.GuardHelper}).SQLStatus
		deps.Doctor, deps.DoctorOnly = wireDoctor(program.Path)
		deps.RedisStatus = (&blackbox.RedisStatusAsker{Elev: blackbox.OSElevator{}, Program: program.Path, Guard: blackbox.GuardHelper}).RedisStatus
		deps.MongoStatus = (&blackbox.MongoStatusAsker{Elev: blackbox.OSElevator{}, Program: program.Path, Guard: blackbox.GuardHelper}).MongoStatus
	}
	return []server.Option{server.WithBlackbox(deps)}, server.NewBlackboxGlancer(deps)
}

// wireDoctor gives the app both doctor doors from one asker: the full pass and the quiet subset (`only`), so a re-check of one
// failed check does not run all twelve. Both go through the same guard and need no elevation (BL-1107).
func wireDoctor(programPath string) (doctor func(context.Context) ([]byte, error), doctorOnly func(context.Context, []string) ([]byte, error)) {
	a := &blackbox.DoctorAsker{Elev: blackbox.OSElevator{}, Program: programPath, Guard: blackbox.GuardHelper}
	return a.Doctor, a.DoctorOnly
}
