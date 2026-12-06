package auditlog

import "encoding/json"

func jsonUnmarshal(line string, r *Record) error { return json.Unmarshal([]byte(line), r) }
