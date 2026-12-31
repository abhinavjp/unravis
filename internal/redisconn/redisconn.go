// Package redisconn keeps the Redis connection details a person types when they add Redis to a case or to a Blackbox check: a name,
// the server's host and port, an optional user name and an optional password. It works like internal/sqlconn: the file is sealed for the
// current user (DPAPI on Windows), the password is stored only when the person asked to remember it, and a password is never returned to
// the browser. In the shared (key keeper) layout the keeper holds this file and Unravis asks it by name.
//
// A Redis server may have no password at all (the default user with no AUTH), so the password is always optional.
package redisconn

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/sealedfile"
)

const (
	MaxRecords  = 20
	DefaultPort = 6379
	maxFileSize = 1 << 20
	maxText     = 200
	maxHost     = 255
	maxUser     = 64
	maxPassword = 256
)

var (
	ErrUnavailable = errors.New("saved Redis connections are unavailable")
	ErrCorrupt     = errors.New("saved Redis connections could not be read")
	ErrNotFound    = errors.New("saved Redis connection was not found")
	ErrInvalid     = errors.New("saved Redis connection details are invalid")
	// ErrFull means MaxRecords connections are already saved and this one is new. Nothing is removed to make room: a saved password is the
	// owner's to delete, never quietly dropped.
	ErrFull = errors.New("the list of saved Redis connections is full")
)

// Input is what the browser sends. Password is never returned.
type Input struct {
	Label            string `json:"label"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	Username         string `json:"username"`
	Password         string `json:"password"`
	RememberPassword bool   `json:"rememberPassword"`
}

// Recent is the part safe to return to the browser.
type Recent struct {
	ID          string    `json:"id"`
	Label       string    `json:"label"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Username    string    `json:"username"`
	HasPassword bool      `json:"hasPassword"`
	SavedAt     time.Time `json:"savedAt"`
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

// NewDefault sits beside the saved SQL Server and MongoDB connections (same folder, same sealing).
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
	return New(filepath.Join(base, "redisconnections.dat"), protector)
}

func clean(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text))
}

// validUser mirrors the Redis user rule of the Blackbox (no space, no control character, 64 bytes at most); empty means the default user.
func validUser(user string) bool {
	if user == "" {
		return true
	}
	return len(user) <= maxUser && utf8.ValidString(user) && !strings.ContainsFunc(user, func(r rune) bool { return r <= 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) })
}

// validPassword: empty is fine (a Redis with no password); otherwise 256 bytes at most and no control character.
func validPassword(pw string) bool {
	return len(pw) <= maxPassword && !strings.ContainsFunc(pw, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

func validate(in Input) (stored, error) {
	host := strings.Trim(strings.TrimSpace(in.Host), "[]")
	port := in.Port
	if port == 0 {
		port = DefaultPort
	}
	if host == "" || len(host) > maxHost || port < 1 || port > 65535 ||
		strings.ContainsFunc(host, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`/;=@'"`, r)
		}) {
		return stored{}, ErrInvalid
	}
	user := strings.TrimSpace(in.Username)
	if !validUser(user) || !validPassword(in.Password) {
		return stored{}, ErrInvalid
	}
	rec := stored{Recent: Recent{Host: host, Port: port, Username: user}}
	rec.Label = clean(in.Label)
	if rec.Label == "" {
		rec.Label = net.JoinHostPort(host, strconv.Itoa(port))
	}
	if len(rec.Label) > maxText {
		return stored{}, ErrInvalid
	}
	if in.RememberPassword && in.Password != "" {
		rec.Password = in.Password
		rec.HasPassword = true
	}
	return rec, nil
}

// Normalize reads and checks typed details exactly as Save does and returns the record without an id or a save time. The password is
// not kept: HasPassword only says one was offered and would be remembered. It lets a fake store follow the same rules as the real one.
func Normalize(in Input) (Recent, error) {
	rec, err := validate(in)
	if err != nil {
		return Recent{}, err
	}
	return rec.Recent, nil
}

// Same is whether two records name the same server and user (the host is compared without regard to case).
func Same(a, b Recent) bool {
	return strings.EqualFold(a.Host, b.Host) && a.Port == b.Port && a.Username == b.Username
}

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

// Save stores the details. The same host, port and user replaces its earlier entry (newest first). A new entry when MaxRecords are already
// saved is refused with ErrFull and the file is left as it was. A blank password with "Remember password" still ticked keeps the one stored
// earlier for the same server and user.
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
		if Same(prior.Recent, rec.Recent) {
			rec.ID = prior.ID
			if rec.Password == "" && in.RememberPassword && prior.Password != "" {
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
			return Input{Label: r.Label, Host: r.Host, Port: r.Port, Username: r.Username, Password: r.Password}, nil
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
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return vault{}, ErrUnavailable
	}
	if len(data) == 0 || len(data) > maxFileSize {
		return vault{}, ErrCorrupt
	}
	plain, err := s.protector.Unprotect(data)
	if err != nil && !errors.Is(err, sealedfile.ErrBadData) {
		return vault{}, ErrUnavailable // the sealing service failed, which says nothing about the file (BL-1561)
	}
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
	if err := sealedfile.WriteAtomic(s.path, ".redisconnections-*.tmp", ciphertext); err != nil {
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

// Path is the sealed file this service reads.
func (s *Service) Path() string { return s.path }
