package main

import "testing"

// BL-1117: the app route must get both doctor doors, not only the full pass; without the second one the quiet re-check
// always ran all twelve checks and filtered afterwards.
func TestBL1117WireDoctorGivesBothDoors(t *testing.T) {
	doctor, only := wireDoctor(`C:\nowhere\unravis-blackbox.exe`)
	if doctor == nil {
		t.Fatal("wireDoctor must return the full-pass door")
	}
	if only == nil {
		t.Fatal("wireDoctor must return the quiet subset door (DoctorOnly)")
	}
}
