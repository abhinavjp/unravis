package ops

import "api-audit-explorer/internal/clicore"

// Intent is what the reader means to say about an ended call. The exit-code table of the command line is fixed (clicore/codes.go), so
// each intent of the spec is mapped onto an existing code.
type Intent int

const (
	// Denied: policy, not SYSTEM, not signed, not marked. PERMISSION_DENIED, exit 4.
	Denied Intent = iota + 1
	// Locked: a sealed case the reader cannot open. CASE_LOCKED, exit 4.
	Locked
	// NotFound: the source, case or group does not exist. NOT_FOUND, exit 5.
	NotFound
	// CutByCap: a cap cut the answer; what exists is still printed. INCOMPLETE, exit 7.
	CutByCap
	// Busy: two readers already run and the third waited out its time. INCOMPLETE, exit 7.
	Busy
	// BadArgument: a flag or a time that is not allowed. INVALID_ARGUMENT, exit 2.
	BadArgument
)

// CodeFor maps an intent to the error code the command ends with. An intent that is not known is INTERNAL (exit 1): the reader never
// ends 0 on something it does not understand.
func CodeFor(intent Intent) clicore.Code {
	switch intent {
	case Denied:
		return clicore.CodePermissionDenied
	case Locked:
		return clicore.CodeCaseLocked
	case NotFound:
		return clicore.CodeNotFound
	case CutByCap, Busy:
		return clicore.CodeIncomplete
	case BadArgument:
		return clicore.CodeInvalidArgument
	}
	return clicore.CodeInternal
}
