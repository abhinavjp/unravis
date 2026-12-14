package blackbox

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// OSEnv is the real Env. IsAdmin is in service_windows.go / service_other.go.
type OSEnv struct{}

// ExePath is the program that is running.
func (OSEnv) ExePath() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// ProgramDir is %ProgramFiles%\Unravis Blackbox.
func (OSEnv) ProgramDir() (string, error) {
	pf := os.Getenv("ProgramFiles")
	if pf == "" {
		return "", errors.New("the ProgramFiles folder is not set on this computer")
	}
	return filepath.Join(pf, "Unravis Blackbox"), nil
}

// PortFree tries to listen on the port and lets go again.
func (OSEnv) PortFree(bind string, port int) error {
	ln, err := net.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return ln.Close()
}

// FolderWritable writes and removes a small file in dir.
func (OSEnv) FolderWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_, werr := f.WriteString("ok")
	cerr := f.Close()
	rerr := os.Remove(name)
	for _, e := range []error{werr, cerr, rerr} {
		if e != nil {
			return e
		}
	}
	return nil
}

// FileSHA256 is the hex SHA-256 of the file.
func (OSEnv) FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ProbeStatus asks the status page at host:port for /status with the key, and checks
// that a request without the key is refused.
func (OSEnv) ProbeStatus(host string, port int, key string) error {
	url := fmt.Sprintf("http://%s/status", net.JoinHostPort(host, strconv.Itoa(port)))
	c := probeClient()
	var last error
	for i := 0; i < 8; i++ { // the service may need a moment to open the port
		last = probeOnce(c, url, key)
		if last == nil {
			return nil
		}
		time.Sleep(probeRetryPause)
	}
	return last
}

// probeRetryPause is the wait between probe tries; a test shortens it.
var probeRetryPause = 500 * time.Millisecond

// probeClient is the HTTP client of the install and change probes. The read key travels in a header, so, like
// NewSharedTransport, it never goes through a proxy named by HTTP_PROXY or HTTPS_PROXY (a recorder bound to a LAN
// address or a host name is not loopback, so the default client would hand the key to that proxy), and a redirect is
// never followed (the default client forwards the key header to wherever the redirect points). A redirect is an
// answer that is not 200 or 401, so the probe fails.
func probeClient() *http.Client {
	return &http.Client{
		Timeout:       3 * time.Second,
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func probeOnce(c *http.Client, url, key string) error {
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set(KeyHeader, key)
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("answered %d with the key", resp.StatusCode)
	}
	req2, _ := http.NewRequest(http.MethodGet, url, nil)
	resp2, err := c.Do(req2)
	if err != nil {
		return err
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("answered %d without the key", resp2.StatusCode)
	}
	return nil
}

// ProbeAlive asks the status page at host:port for /status WITHOUT a key and
// expects 401: the recorder is up and refuses a caller with no key. It needs no
// read key, so the elevated helper can use it after an update (see AliveProber).
func (OSEnv) ProbeAlive(host string, port int) error {
	url := fmt.Sprintf("http://%s/status", net.JoinHostPort(host, strconv.Itoa(port)))
	c := probeClient()
	var last error
	for i := 0; i < 8; i++ { // the service may need a moment to open the port
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		resp, err := c.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return nil
			}
			err = fmt.Errorf("answered %d without a key", resp.StatusCode)
		}
		last = err
		time.Sleep(probeRetryPause)
	}
	return last
}

// Sleep pauses.
func (OSEnv) Sleep(d time.Duration) { time.Sleep(d) }
