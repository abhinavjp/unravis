package datadir

import (
	"strings"
	"testing"
)

func goodPin() ReaderPin {
	return ReaderPin{
		Path: `C:\Program Files\Unravis\bin\unravis.exe`, SHA256: strings.Repeat("A", 64), Signers: []string{strings.Repeat("b", 64)},
		Security: FolderSecurity{Owner: "S-1-5-18", ACEs: []FolderACE{{Type: aceAllowed, Mask: keySetValue, SID: "S-1-5-32-544"}}},
	}
}

func TestReaderPinValidate(t *testing.T) {
	if _, err := goodPin().Validate(); err != nil {
		t.Fatalf("a whole record: %v", err)
	}
	for name, mut := range map[string]func(*ReaderPin){
		"users may write the key": func(p *ReaderPin) {
			p.Security.ACEs = append(p.Security.ACEs, FolderACE{Type: aceAllowed, Mask: keySetValue, SID: "S-1-5-32-545"})
		},
		"owned by a person": func(p *ReaderPin) { p.Security.Owner = "S-1-5-21-1-2-3-1001" },
		"no access list":    func(p *ReaderPin) { p.Security.NullDACL = true },
		"relative path":     func(p *ReaderPin) { p.Path = `bin\unravis.exe` },
		"not a program":     func(p *ReaderPin) { p.Path = `C:\x\unravis.dll` },
		"short hash":        func(p *ReaderPin) { p.SHA256 = "abc" },
		"no signers":        func(p *ReaderPin) { p.Signers = nil },
		"bad signer":        func(p *ReaderPin) { p.Signers = []string{"zz"} },
		"hash not hex":      func(p *ReaderPin) { p.SHA256 = strings.Repeat("g", 64) },
	} {
		p := goodPin()
		mut(&p)
		if _, err := p.Validate(); err == nil {
			t.Errorf("%s: want refused", name)
		}
	}
}
