package auditlog

import "strings"

// This file reads the DACL of a folder from its SDDL text (the form GetNamedSecurityInfo gives through SecurityDescriptor.String). It has
// no Windows calls, so the rules are tested everywhere.

// Rights that let an account change a folder or what is in it: write data / add file (0x2), append data / add subfolder (0x4), write EA
// (0x10), delete child (0x40), write attributes (0x100), DELETE (0x10000), WRITE_DAC (0x40000), WRITE_OWNER (0x80000), and the generic
// write (0x40000000) and all (0x10000000).
const dangerousRights uint32 = 0x2 | 0x4 | 0x10 | 0x40 | 0x100 | 0x10000 | 0x40000 | 0x80000 | 0x40000000 | 0x10000000

// rightCodes are the two-letter right codes of SDDL (file objects), as masks.
var rightCodes = map[string]uint32{
	"GA": 0x10000000, "GR": 0x80000000, "GW": 0x40000000, "GX": 0x20000000,
	"RC": 0x20000, "SD": 0x10000, "WD": 0x40000, "WO": 0x80000,
	"FA": 0x1F01FF, "FR": 0x120089, "FW": 0x120116, "FX": 0x1200A0,
}

// rightsMask turns the rights field of an ACE into a mask. ok is false for a form it does not know (the caller then treats the ACE as
// dangerous: fail closed).
func rightsMask(f string) (mask uint32, ok bool) {
	f = strings.TrimSpace(f)
	if strings.HasPrefix(f, "0x") || strings.HasPrefix(f, "0X") {
		var v uint64
		for _, c := range f[2:] {
			d := strings.IndexRune("0123456789abcdef", c|0x20)
			if d < 0 {
				return 0, false
			}
			v = v<<4 | uint64(d)
			if v > 0xFFFFFFFF {
				return 0, false
			}
		}
		return uint32(v), len(f) > 2
	}
	if len(f)%2 != 0 {
		return 0, false
	}
	for i := 0; i < len(f); i += 2 {
		m, known := rightCodes[f[i:i+2]]
		if !known {
			return 0, false
		}
		mask |= m
	}
	return mask, true
}

// splitACEs returns the text inside each top-level pair of parentheses of the DACL part. A conditional ACE has parentheses inside its
// last field; they are kept in the text of that ACE.
func splitACEs(dacl string) []string {
	var out []string
	depth, start := 0, 0
	for i, c := range dacl {
		switch c {
		case '(':
			if depth == 0 {
				start = i + 1
			}
			depth++
		case ')':
			if depth > 0 {
				depth--
				if depth == 0 {
					out = append(out, dacl[start:i])
				}
			}
		}
	}
	return out
}

// untrustedWriters returns the trustees (as SDDL writes them) that an ALLOW entry of the DACL gives a right to write, delete or append,
// and that are not in trusted. SYSTEM, Administrators, CREATOR OWNER and OWNER RIGHTS are always trusted. A DACL that is missing (a null
// DACL gives everyone everything) or an entry that cannot be read is reported with the trustee "?". Deny entries only take rights away
// and are ignored.
func untrustedWriters(sddl string, trusted ...string) []string {
	i := strings.Index(sddl, "D:")
	if i < 0 {
		return []string{"?"}
	}
	dacl := sddl[i+2:] // the DACL only is asked of the system, so no SACL follows
	flags := dacl
	if p := strings.Index(dacl, "("); p >= 0 {
		flags = dacl[:p]
	}
	if strings.Contains(flags, "NO_ACCESS_CONTROL") {
		return []string{"?"}
	}
	ok := map[string]bool{"SY": true, "BA": true, "CO": true, "OW": true, "S-1-5-18": true, "S-1-5-32-544": true}
	for _, t := range trusted {
		if t != "" {
			ok[strings.ToUpper(t)] = true
		}
	}
	var bad []string
	for _, ace := range splitACEs(dacl) {
		fields := strings.SplitN(ace, ";", 7)
		if len(fields) < 6 {
			bad = append(bad, "?")
			continue
		}
		kind, rights, who := fields[0], fields[2], strings.ToUpper(strings.TrimSpace(fields[5]))
		switch kind {
		case "A", "OA", "XA", "ZA": // the allow forms
		default:
			continue // deny, audit, alarm and label entries take nothing or give nothing
		}
		mask, known := rightsMask(rights)
		if known && mask&dangerousRights == 0 {
			continue
		}
		if !ok[who] {
			bad = append(bad, who)
		}
	}
	return bad
}
