package main

import (
	"api-audit-explorer/internal/blackbox"
)

// runMongoStatus is `mongo-status`: read-only, no elevation, no service call, no connection to Mongo and no read of the
// sealed login. It reads the public status file the recorder writes (blackbox.ReadMongoStatus) and nothing else, so a
// PC where the file is missing or old answers "unknown" rather than a guess about whether Mongo is installed.
func runMongoStatus(configPath string, d deps, ans answer) int {
	cfg, err := blackbox.LoadConfigForRead(configPath)
	if err != nil {
		return ans.fail(readConfigError(err))
	}
	now := d.now()
	w := blackbox.DescribeMongo(blackbox.ReadMongoStatus(cfg.Folder, now), now)
	text := w.Say
	if w.AcceptedRemote {
		text += "\nAnother server (accepted) " + w.AcceptedRemoteAddress
	}
	extra := map[string]any{"mongo": w}
	if w.ShowScript {
		script := blackbox.MongoAclScript()
		text += "\n\n" + script
		extra["aclScript"] = script
	}
	return ans.ok(text, extra)
}
