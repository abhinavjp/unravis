package datadir

import "testing"

// SWP-1213-1: the folder of the Blackbox settings copy and the copy itself may be changed only by the administrators, the system and
// services; others may read.
func TestCheckReadOnlyFolderAndFile(t *testing.T) {
	const user = "S-1-5-21-1-2-3-1001"
	const users = "S-1-5-32-545"
	recorder := FolderSecurity{Owner: "S-1-5-32-544", ACEs: []FolderACE{
		{Type: 0, Mask: 0x1F01FF, SID: "S-1-5-18"}, {Type: 0, Mask: 0x1F01FF, SID: "S-1-5-32-544"}, {Type: 0, Mask: 0x1200A9, SID: users},
	}}
	if err := CheckReadOnlyFolder("folder", recorder); err != nil {
		t.Fatalf("the recorder's folder (read and execute for Users) must pass: %v", err)
	}
	if err := CheckReadOnlyFile("file", recorder); err != nil {
		t.Fatalf("a copy that inherits it must pass: %v", err)
	}
	for name, fs := range map[string]FolderSecurity{
		"owned by a person":          {Owner: user},
		"a link":                     {Owner: "S-1-5-18", Reparse: true},
		"Users may add files":        {Owner: "S-1-5-18", ACEs: []FolderACE{{Type: 0, Mask: 0x2, SID: users}}},
		"a person may add folders":   {Owner: "S-1-5-18", ACEs: []FolderACE{{Type: 0, Mask: 0x4, SID: user}}},
		"a person may write generic": {Owner: "S-1-5-18", ACEs: []FolderACE{{Type: 0, Mask: 0x40000000, SID: user}}},
		"no access list":             {Owner: "S-1-5-18", NullDACL: true},
	} {
		if CheckReadOnlyFolder("folder", fs) == nil {
			t.Errorf("folder %s passed", name)
		}
		if CheckReadOnlyFile("file", fs) == nil {
			t.Errorf("file %s passed", name)
		}
	}
	// CheckFolder alone (the shared data folder rule) lets Users add files; the read-only rule does not.
	addOnly := FolderSecurity{Owner: "S-1-5-18", ACEs: []FolderACE{{Type: 0, Mask: 0x6, SID: users}}}
	if CheckFolder("folder", addOnly) != nil || CheckReadOnlyFolder("folder", addOnly) == nil {
		t.Fatal("only the read-only rule refuses a folder where others may add files")
	}
	writeAttrs := FolderSecurity{Owner: "S-1-5-18", ACEs: []FolderACE{{Type: 0, Mask: 0x110, SID: user}}}
	if CheckReadOnlyFile("file", writeAttrs) == nil {
		t.Fatal("a person who may write a file's attributes must not pass")
	}
}
