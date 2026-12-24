package sealedfile

// IsSavedID reports whether id has the shape the SQL and MongoDB saved lists give a record when they save it: 32 lower-case hex digits. Only the move into
// the key keeper brings records with their ids, so anything else was not made by Unravis (BL-613, BL-620).
func IsSavedID(id string) bool {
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
