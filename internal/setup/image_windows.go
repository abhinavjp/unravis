//go:build windows

package setup

import "api-audit-explorer/internal/authenticode"

// The installer's side of the AI reader record: it hashes the installed program and reads the thumbprint of the leaf certificate that
// signed it. The key keeper checks a caller with the same code (internal/authenticode), so the two always agree on what a file is.

// inspectImage opens the file for reading with writers locked out, hashes it and reads its Authenticode signer from the same handle.
func inspectImage(path string) (Image, error) {
	sum, signer, err := authenticode.Inspect(path)
	if err != nil {
		return Image{}, err
	}
	return Image{SHA256: sum, Signer: signer}, nil
}
