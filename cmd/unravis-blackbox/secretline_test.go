package main

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// cutReader returns its text and then a read error that is not the end of input.
type cutReader struct {
	r   io.Reader
	err error
}

func (c *cutReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if errors.Is(err, io.EOF) {
		return n, c.err
	}
	return n, err
}

func TestReadSecretLine(t *testing.T) {
	cases := []struct {
		name, in string
		want     string
		wantErr  bool
	}{
		{"lf", "secret\nrest", "secret", false},
		{"crlf", "secret\r\nrest", "secret", false},
		{"eof ends the line", "secret", "secret", false},
		{"at the limit", "12345678\n", "12345678", false},
		{"too long", "123456789\n", "", true},
	}
	for _, tc := range cases {
		got, err := readSecretLine(strings.NewReader(tc.in), 8)
		if (err != nil) != tc.wantErr || string(got) != tc.want {
			t.Errorf("%s: got %q, %v; want %q, error %v", tc.name, got, err, tc.want, tc.wantErr)
		}
	}
}

// A read that fails part-way must not return the partial input as if it were the whole secret.
func TestReadSecretLineCutReadIsAnError(t *testing.T) {
	cut := errors.New("console read failed")
	got, err := readSecretLine(&cutReader{r: strings.NewReader("sec"), err: cut}, 64)
	if !errors.Is(err, cut) {
		t.Fatalf("error = %v, want the read error", err)
	}
	if got != nil {
		t.Fatalf("got %q, want no input after a failed read", got)
	}
}
