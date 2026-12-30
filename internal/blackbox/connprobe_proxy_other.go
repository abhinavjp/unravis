//go:build !windows

package blackbox

import (
	"context"
	"net/url"
	"time"
)

// systemProxy: off Windows the environment (already read) is the whole setting.
var systemProxy = func(context.Context, *url.URL, time.Duration) (string, string, error) { return "", "none", nil }
