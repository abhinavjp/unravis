// Package sqlconn keeps the SQL Server connection details a person types in the create wizard, the way SQL Server Management Studio does:
// server, login, optionally the password, database and encryption choices. They are only stored for now; nothing connects with them yet.
// The file is sealed for the current user (DPAPI on Windows) and holds the password only when the person asked to remember it.
package sqlconn

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"api-audit-explorer/internal/sealedfile"
)

const (
	MaxRecords  = 40
	maxFileSize = 1 << 20
	maxText     = 200
)

var (
	ErrUnavailable = errors.New("saved SQL Server connections are unavailable")
	ErrCorrupt     = errors.New("saved SQL Server connections could not be read")
	ErrNotFound    = errors.New("saved SQL Server connection was not found")
	ErrInvalid     = errors.New("SQL Server connection details are invalid")
	// ErrFull means MaxRecords connections are already saved and this one is new. Nothing is removed to make room: a saved password is the
	// owner's to delete, never quietly dropped.
	ErrFull = errors.New("the list of saved SQL Server connections is full")
	// ErrPasswordAgain means a re-save with a blank password asked for weaker encryption than the saved entry has. The stored password
	// is carried over only when encryption stays as strict, so nobody can re-save a connection (in the shared keeper, someone else's)
	// to send its saved password over a weaker or unchecked channel.
	ErrPasswordAgain = errors.New("type the password again to save weaker encryption settings")
)

const (
	AuthSQL     = "sql"
	AuthWindows = "windows"

	EncryptMandatory = "mandatory"
	EncryptOptional  = "optional"
	EncryptStrict    = "strict"
)

// Input is what the browser sends. Password is never returned.
type Input struct {
	Label                  string `json:"label"`
	Server                 string `json:"server"`
	Auth                   string `json:"auth"`
	Username               string `json:"username"`
	Password               string `json:"password"`
	RememberPassword       bool   `json:"rememberPassword"`
	Database               string `json:"database"`
	Encrypt                string `json:"encrypt"`
	TrustServerCertificate bool   `json:"trustServerCertificate"`
}

// Recent is the part safe to return to the browser.
type Recent struct {
	ID                     string    `json:"id"`
	Label                  string    `json:"label"`
	Server                 string    `json:"server"`
	Host                   string    `json:"host"`
	Port                   int       `json:"port"`
	Auth                   string    `json:"auth"`
	Username               string    `json:"username"`
	Database               string    `json:"database"`
	Encrypt                string    `json:"encrypt"`
	TrustServerCertificate bool      `json:"trustServerCertificate"`
	HasPassword            bool      `json:"hasPassword"`
	SavedAt                time.Time `json:"savedAt"`
}

type stored struct {
	Recent
	Password string `json:"password,omitempty"`
}

type vault struct {
	Version int      `json:"version"`
	Records []stored `json:"records"`
}

type Service struct {
	path      string
	protector sealedfile.Protector
	mu        sync.Mutex
}

func New(path string, protector sealedfile.Protector) (*Service, error) {
	if path == "" || protector == nil {
		return nil, ErrUnavailable
	}
	return &Service{path: path, protector: protector}, nil
}

// NewDefault sits beside the saved MongoDB connections (same folder, same sealing).
func NewDefault(getenv func(string) string) (*Service, error) {
	base := ""
	if getenv != nil {
		base = getenv("AUDIT_CONFIG_DIR")
	}
	if base == "" {
		var err error
		if base, err = os.UserConfigDir(); err != nil {
			return nil, ErrUnavailable
		}
		base = filepath.Join(base, "APIAuditExplorer")
	}
	protector, err := sealedfile.CurrentUser()
	if err != nil {
		return nil, ErrUnavailable
	}
	return New(filepath.Join(base, "sqlconnections.dat"), protector)
}

// SplitServer reads SSMS "Server name": "host", "host,port", "host:port" or "tcp:host,port". A named instance ("host\SQL") keeps its name in
// the host and uses the default port; looking the instance port up is for the day the connection is made. Port 0 means the default 1433.
func SplitServer(text string) (host string, port int, ok bool) {
	raw := strings.TrimSpace(text)
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "tcp:"), "TCP:")
	if raw == "" || len(raw) > maxText {
		return "", 0, false
	}
	hostPart, portPart := raw, ""
	if strings.HasPrefix(raw, "[") {
		// A bracketed IPv6 address: "[::1]", "[::1],1433" or "[::1]:1433". Only a comma or a colon may follow the bracket.
		end := strings.IndexByte(raw, ']')
		if end < 0 {
			return "", 0, false
		}
		hostPart = raw[1:end]
		if rest := strings.TrimSpace(raw[end+1:]); rest != "" {
			if rest[0] != ',' && rest[0] != ':' {
				return "", 0, false
			}
			portPart = strings.TrimSpace(rest[1:])
		}
	} else if i := strings.LastIndexAny(raw, ",:"); i >= 0 {
		// A bare IPv6 address has several colons and no comma; only one separator splits host from port.
		if raw[i] == ',' || strings.Count(raw, ":") == 1 {
			hostPart, portPart = strings.TrimSpace(raw[:i]), strings.TrimSpace(raw[i+1:])
		}
	}
	hostPart = strings.TrimSpace(hostPart)
	if hostPart == "" || strings.ContainsFunc(hostPart, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`/;=@'"[]`, r)
	}) {
		return "", 0, false
	}
	if portPart != "" {
		n, err := strconv.Atoi(portPart)
		if err != nil || n < 1 || n > 65535 {
			return "", 0, false
		}
		port = n
	}
	return hostPart, port, true
}

func clean(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text))
}

func validate(in Input) (stored, error) {
	host, port, ok := SplitServer(in.Server)
	if !ok {
		return stored{}, ErrInvalid
	}
	if port == 0 {
		port = 1433
	}
	rec := stored{Recent: Recent{
		Server: net.JoinHostPort(host, strconv.Itoa(port)), Host: host, Port: port, Auth: in.Auth,
		Username: clean(in.Username), Database: clean(in.Database), Encrypt: in.Encrypt, TrustServerCertificate: in.TrustServerCertificate,
	}}
	// "host,port" is how the person wrote it; keep that spelling for the list.
	if strings.Contains(in.Server, ",") {
		rec.Server = host + "," + strconv.Itoa(port)
	}
	if rec.Encrypt == "" {
		rec.Encrypt = EncryptMandatory
	}
	switch rec.Auth {
	case AuthSQL:
		if rec.Username == "" || len(rec.Username) > maxText || len(in.Password) > 512 {
			return stored{}, ErrInvalid
		}
	case AuthWindows:
		rec.Username = ""
	default:
		return stored{}, ErrInvalid
	}
	if rec.Encrypt != EncryptMandatory && rec.Encrypt != EncryptOptional && rec.Encrypt != EncryptStrict {
		return stored{}, ErrInvalid
	}
	if len(rec.Database) > maxText {
		return stored{}, ErrInvalid
	}
	rec.Label = clean(in.Label)
	if rec.Label == "" {
		rec.Label = rec.Server
	}
	if len(rec.Label) > maxText {
		return stored{}, ErrInvalid
	}
	if in.RememberPassword && rec.Auth == AuthSQL && in.Password != "" {
		rec.Password = in.Password
		rec.HasPassword = true
	}
	return rec, nil
}

// Normalize reads and checks typed details exactly as Save does (server spelling, host and port, limits, Windows login, encryption
// word) and returns the record without an id or a save time. The password is not kept: HasPassword only says one was offered and
// would be remembered. It exists so a fake store can follow the same rules as the real one.
func Normalize(in Input) (Recent, error) {
	rec, err := validate(in)
	if err != nil {
		return Recent{}, err
	}
	return rec.Recent, nil
}

// encryptRank orders the encryption choices from weakest to strictest.
func encryptRank(e string) int {
	switch e {
	case EncryptOptional:
		return 0
	case EncryptStrict:
		return 2
	}
	return 1
}

// KeepsPassword reports whether next encrypts at least as strictly as prior: the same or a stricter choice, and the server
// certificate still checked when it was before. A blank password may keep the saved one only then.
func KeepsPassword(next, prior Recent) bool {
	return encryptRank(next.Encrypt) >= encryptRank(prior.Encrypt) && (!next.TrustServerCertificate || prior.TrustServerCertificate)
}

func asStrict(next, prior stored) bool { return KeepsPassword(next.Recent, prior.Recent) }

func (s *Service) List() ([]Recent, error) {
	v, err := s.read()
	if err != nil {
		return nil, err
	}
	out := make([]Recent, len(v.Records))
	for i := range v.Records {
		out[i] = v.Records[i].Recent
	}
	return out, nil
}

// Save stores the details. The same server, login and database replaces its earlier entry (newest first). A new entry when MaxRecords are
// already saved is refused with ErrFull and the file is left as it was.
func (s *Service) Save(in Input) (Recent, error) {
	rec, err := validate(in)
	if err != nil {
		return Recent{}, err
	}
	id, err := newID()
	if err != nil {
		return Recent{}, err
	}
	rec.ID, rec.SavedAt = id, time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := sealedfile.Lock(s.path)
	if err != nil {
		return Recent{}, ErrUnavailable
	}
	defer unlock()
	v, err := s.readLocked()
	if err != nil {
		return Recent{}, err
	}
	for i, prior := range v.Records {
		if prior.Host == rec.Host && prior.Port == rec.Port && prior.Username == rec.Username && prior.Auth == rec.Auth && strings.EqualFold(prior.Database, rec.Database) {
			rec.ID = prior.ID
			// A blank password with "Remember password" still ticked keeps the one stored earlier, but only when encryption stays as
			// strict as it was.
			if rec.Password == "" && in.RememberPassword && rec.Auth == AuthSQL && prior.Password != "" {
				if !asStrict(rec, prior) {
					return Recent{}, ErrPasswordAgain
				}
				rec.Password, rec.HasPassword = prior.Password, true
			}
			v.Records = append(v.Records[:i], v.Records[i+1:]...)
			break
		}
	}
	if len(v.Records) >= MaxRecords {
		return Recent{}, ErrFull
	}
	v.Records = append([]stored{rec}, v.Records...)
	if err := s.write(v); err != nil {
		return Recent{}, err
	}
	return rec.Recent, nil
}

// Resolve returns a saved entry with its stored password, for the server side only: it is used to open a connection and is never sent to the browser.
func (s *Service) Resolve(id string) (Input, error) {
	v, err := s.read()
	if err != nil {
		return Input{}, err
	}
	for _, r := range v.Records {
		if r.ID == id {
			return Input{
				Label: r.Label, Server: r.Server, Auth: r.Auth, Username: r.Username, Password: r.Password,
				Database: r.Database, Encrypt: r.Encrypt, TrustServerCertificate: r.TrustServerCertificate,
			}, nil
		}
	}
	return Input{}, ErrNotFound
}

func (s *Service) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := sealedfile.Lock(s.path)
	if err != nil {
		return ErrUnavailable
	}
	defer unlock()
	v, err := s.readLocked()
	if err != nil {
		return err
	}
	for i, record := range v.Records {
		if record.ID == id {
			v.Records = append(v.Records[:i], v.Records[i+1:]...)
			return s.write(v)
		}
	}
	return ErrNotFound
}

func (s *Service) read() (vault, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := sealedfile.Lock(s.path)
	if err != nil {
		return vault{}, ErrUnavailable
	}
	defer unlock()
	return s.readLocked()
}

func (s *Service) readLocked() (vault, error) {
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return vault{Version: 1, Records: []stored{}}, nil
	}
	if err != nil {
		return vault{}, ErrUnavailable
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return vault{}, ErrUnavailable
	}
	if len(data) == 0 || len(data) > maxFileSize {
		return vault{}, ErrCorrupt
	}
	plain, err := s.protector.Unprotect(data)
	if err != nil || len(plain) == 0 {
		return vault{}, ErrCorrupt
	}
	var v vault
	decoder := json.NewDecoder(bytes.NewReader(plain))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&v) != nil || v.Version != 1 || v.Records == nil || len(v.Records) > MaxRecords {
		return vault{}, ErrCorrupt
	}
	seen := map[string]struct{}{}
	for _, record := range v.Records {
		if record.ID == "" || len(record.ID) > 64 || record.Host == "" || record.HasPassword != (record.Password != "") {
			return vault{}, ErrCorrupt
		}
		if _, dup := seen[record.ID]; dup {
			return vault{}, ErrCorrupt
		}
		seen[record.ID] = struct{}{}
	}
	return v, nil
}

func (s *Service) write(v vault) error {
	plain, err := json.Marshal(v)
	if err != nil || len(plain) > maxFileSize {
		return ErrCorrupt
	}
	ciphertext, err := s.protector.Protect(plain)
	if err != nil || len(ciphertext) == 0 || len(ciphertext) > maxFileSize {
		return ErrUnavailable
	}
	if err := sealedfile.WriteAtomic(s.path, ".sqlconnections-*.tmp", ciphertext); err != nil {
		return ErrUnavailable
	}
	return nil
}

func newID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// Record is one saved connection with its stored password. Only the move into the key keeper (P14) handles it: Export reads every record
// from an old per-user file and Import writes them into the keeper's file. It is never sent to the browser.
type Record = stored

// Export returns every saved record, password included, for the move into the key keeper.
func (s *Service) Export() ([]Record, error) {
	v, err := s.read()
	if err != nil {
		return nil, err
	}
	return v.Records, nil
}

// checkedRecord runs one imported record through the checks Save applies to typed details, so a record that arrives over the keeper pipe
// is held to the same rules as one saved on the page. The dialled "server" text is never taken from the record: it is rebuilt from the
// record's host and port, so a label and host that name one server cannot carry a Server field that points at another. The id and save
// time are kept; every other field is the validated result. A record that Save could never have produced (a bad id, auth or encrypt
// word, an out-of-range port, a host that does not read back as written, or a password that does not match its flag or sign-in kind)
// is ErrInvalid.
// isSavedID reports whether id is one Save made (newID: 32 lower-case hex digits). Only the move into the keeper reaches Import, and it
// carries ids Save made, so a pipe caller cannot put a record under an id of its own choosing shape.
func isSavedID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		if c := id[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// AsImported is rec as Import would store it, so the move can compare an old record with the keeper's copy. A record Import would refuse
// comes back unchanged.
func AsImported(rec Record) Record {
	checked, err := checkedRecord(rec)
	if err != nil {
		return rec
	}
	return checked
}

func checkedRecord(rec Record) (Record, error) {
	if !isSavedID(rec.ID) || rec.Host == "" || rec.HasPassword != (rec.Password != "") {
		return Record{}, ErrInvalid
	}
	rec = repairedBracketHost(rec)
	port := rec.Port
	if port == 0 {
		port = 1433
	}
	if port < 1 || port > 65535 {
		return Record{}, ErrInvalid
	}
	// The comma spelling reads back the same for names, named instances and IPv6 addresses; Server itself is never read.
	checked, err := validate(Input{
		Label: rec.Label, Server: rec.Host + "," + strconv.Itoa(port), Auth: rec.Auth, Username: rec.Username, Password: rec.Password,
		RememberPassword: rec.HasPassword, Database: rec.Database, Encrypt: rec.Encrypt, TrustServerCertificate: rec.TrustServerCertificate,
	})
	if err != nil {
		return Record{}, err
	}
	if checked.Host != rec.Host || checked.Port != port || checked.Password != rec.Password || checked.HasPassword != rec.HasPassword {
		return Record{}, ErrInvalid
	}
	checked.ID, checked.SavedAt = rec.ID, rec.SavedAt
	return checked, nil
}

// repairedBracketHost mends a record saved before bracketed IPv6 was understood: "[::1]:1433" was stored as Host "::1]:1433" with the
// default port, which the checks now refuse, and Import refuses a whole batch for one bad record. The repair is made only when it is
// unambiguous: the part before "]" is an IPv6 address, a valid port follows "]:" or "]," and the record's own port is unset or the
// default (the old code could not have read another). Any other host is returned unchanged for the usual checks to judge.
func repairedBracketHost(rec Record) Record {
	end := strings.IndexByte(rec.Host, ']')
	if end < 0 || strings.ContainsAny(rec.Host[:end], "[]") || (rec.Port != 0 && rec.Port != 1433) {
		return rec
	}
	addr, err := netip.ParseAddr(rec.Host[:end])
	if err != nil || !addr.Is6() {
		return rec
	}
	rest := rec.Host[end+1:]
	if len(rest) < 2 || (rest[0] != ':' && rest[0] != ',') {
		return rec
	}
	n, err := strconv.Atoi(rest[1:])
	if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != rest[1:] {
		return rec
	}
	rec.Host, rec.Port = rec.Host[:end], n
	return rec
}

// Import adds records, keeping their ids and save times, so a page that holds an old id still finds it. Each record is checked and
// rebuilt by checkedRecord first; one record that fails makes the whole call return ErrInvalid with nothing written (a bad record is not
// skipped quietly). A record whose id or whose server, login and database are already saved is skipped (the copy already here wins).
// It returns how many were added. ErrFull means the result would hold more than MaxRecords; nothing is written then.
func (s *Service) Import(records []Record) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := sealedfile.Lock(s.path)
	if err != nil {
		return 0, ErrUnavailable
	}
	defer unlock()
	v, err := s.readLocked()
	if err != nil {
		return 0, err
	}
	added := 0
next:
	for _, rec := range records {
		rec, err := checkedRecord(rec)
		if err != nil {
			return 0, err
		}
		for _, prior := range v.Records {
			if prior.ID == rec.ID || (prior.Host == rec.Host && prior.Port == rec.Port && prior.Username == rec.Username && prior.Auth == rec.Auth && strings.EqualFold(prior.Database, rec.Database)) {
				continue next
			}
		}
		v.Records = append(v.Records, rec)
		added++
	}
	if len(v.Records) > MaxRecords {
		return 0, ErrFull
	}
	if added == 0 {
		return 0, nil
	}
	return added, s.write(v)
}

// Path is the sealed file this service reads.
func (s *Service) Path() string { return s.path }
