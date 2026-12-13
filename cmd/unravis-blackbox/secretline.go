package main

import (
	"errors"
	"io"
)

// readSecretLine reads one line of a secret from r, one byte at a time, so nothing after the line is consumed. A CR is
// dropped, LF ends the line, and the end of input ends it too. Any other read error is a failure: the partial input is
// wiped and not returned, so a read cut off part-way is never taken for the whole secret.
func readSecretLine(r io.Reader, limit int) ([]byte, error) {
	out := make([]byte, 0, limit) // sized once, so append never leaves an unwiped copy of the secret behind
	one := make([]byte, 1)
	for {
		n, err := r.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				return out, nil
			}
			if one[0] != '\r' {
				if len(out) >= limit {
					wipe(out)
					return nil, errors.New("input too long")
				}
				out = append(out, one[0])
			}
		}
		if errors.Is(err, io.EOF) {
			return out, nil // end of input ends the line
		}
		if err != nil {
			wipe(out)
			return nil, err
		}
	}
}
