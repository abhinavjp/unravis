package cmdtree

import (
	"encoding/json"
	"strings"
	"testing"
)

// BL-1175: the table gains an Object column only where the recorder reads the names; a name the login may not see is blank, with a note.
func TestBL1175CLIPrintsObjects(t *testing.T) {
	show := func(objects string) string {
		var s bbSeriesSQL
		if err := json.Unmarshal([]byte(`{"topStatementsState":"rows","topStatements":[{"rank":1,"qHash":"0x1A2B3C4D5E6F7081"`+objects+`}]}`), &s); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := bbSQLTopAndDeadlocks(&out, &s); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if got := show(`,"objects":[{"databaseId":5,"objectId":77,"name":"GetPrice"},{"databaseId":5,"objectId":78}]`); !strings.Contains(got, "OBJECT") || !strings.Contains(got, "GetPrice") || !strings.Contains(got, "1 more have no name") {
		t.Errorf("named:\n%s", got)
	}
	if got := show(""); strings.Contains(got, "OBJECT") || !strings.Contains(got, "sql.objectNames") {
		t.Errorf("not recorded:\n%s", got)
	}
}
