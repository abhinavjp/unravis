package bbsaved

import "testing"

func TestExportImportKeepsIDsKeysAndSkipsDuplicates(t *testing.T) {
	old, _ := open(t)
	e, err := old.Add(AddInput{Name: "web-b", Location: loc(t, "web-b:7788"), Key: secret})
	if err != nil {
		t.Fatal(err)
	}
	recs, err := old.Export()
	if err != nil || len(recs) != 1 {
		t.Fatalf("export: %v", err)
	}
	keeper, _ := open(t)
	if n, err := keeper.Import(recs); err != nil || n != 1 {
		t.Fatalf("import = %d, %v", n, err)
	}
	if k, err := keeper.Key(e.ID); err != nil || k != secret {
		t.Fatalf("key after import: %v", err)
	}
	if n, err := keeper.Import(recs); err != nil || n != 0 {
		t.Fatalf("second import = %d, %v", n, err)
	}
}

// BL-620: the move brings only ids Add made.
func TestImportRefusesAnIDAddDidNotMake(t *testing.T) {
	old, _ := open(t)
	if _, err := old.Add(AddInput{Name: "web-b", Location: loc(t, "web-b:7788"), Key: secret}); err != nil {
		t.Fatal(err)
	}
	recs, err := old.Export()
	if err != nil {
		t.Fatal(err)
	}
	keeper, _ := open(t)
	recs[0].ID = "bb-chosen"
	if n, err := keeper.Import(recs); err != ErrInvalid || n != 0 {
		t.Fatalf("import = %d, %v", n, err)
	}
}
