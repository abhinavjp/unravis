package main

import (
	"api-audit-explorer/internal/blackbox"
)

// runRedisStatus is `redis-status`: read-only, no elevation, no service call, no connection to Redis and no read of the
// sealed password. It reads the public status file the recorder writes (blackbox.ReadRedisStatus) and nothing else, so
// a PC where the file is missing or old answers "unknown" rather than a guess about whether Redis is installed.
func runRedisStatus(configPath string, d deps, ans answer) int {
	cfg, err := blackbox.LoadConfigForRead(configPath)
	if err != nil {
		return ans.fail(readConfigError(err))
	}
	now := d.now()
	w := blackbox.DescribeRedis(blackbox.ReadRedisStatus(cfg.Folder, now), now)
	text := w.Say
	extra := map[string]any{"redis": w}
	if w.ShowScript {
		script := blackbox.RedisAclScript()
		text += "\n\n" + script
		extra["aclScript"] = script
	}
	return ans.ok(text, extra)
}
