//go:build !amd64

package blackbox

func readHypervisor() (present bool, signature string, root, ok bool) { return false, "", false, false }
