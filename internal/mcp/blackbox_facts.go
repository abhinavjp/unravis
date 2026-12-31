package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// blackbox_get_facts (GAP-17, BL-1055): the latest server facts of one Blackbox in a window, and what changed between the readings. The
// recorder writes the facts once an hour (versions, the services of the stack, certificate end dates, the time zone, pending reboot,
// boot time); nothing new is collected. The app route has already shaped every value (closed words for states, a short fingerprint and the
// end date for a certificate, never a subject); this reader keeps only what it names, cleans every string again and caps every list.
const (
	bbFactsMaxServices  = 64
	bbFactsMaxCerts     = 200
	bbFactsMaxSQL       = 16
	bbFactsMaxUnread    = 16
	bbFactsMaxChanges   = 200
	bbFactsMaxBlockList = 200
	bbFactsMaxPaths     = 64
	bbFactsMaxApps      = 64
)

// BlackboxFactsService is one service of the stack.
type BlackboxFactsService struct {
	Name  string `json:"name"`
	State string `json:"state"`
	Start string `json:"start"`
}

// BlackboxFactsSQL is one SQL Server instance and its version text.
type BlackboxFactsSQL struct {
	Instance string `json:"instance"`
	Version  string `json:"version"`
}

// BlackboxFactsCert is one certificate by a short fingerprint and its end date; the subject is never given.
type BlackboxFactsCert struct {
	ID       string `json:"id"`
	NotAfter string `json:"notAfter"`
	DaysLeft int    `json:"daysLeft"`
	State    string `json:"state"`
}

// BlackboxFactsSet is how many entries a set of settings has and a fingerprint of all of them; no entry is given.
type BlackboxFactsSet struct {
	Count int    `json:"count"`
	Hash  string `json:"hash"`
}

// BlackboxFactsLatest is the newest facts reading in the window.
type BlackboxFactsLatest struct {
	T             time.Time              `json:"t"`
	OS            string                 `json:"os,omitempty"`
	IIS           string                 `json:"iis,omitempty"`
	Zone          string                 `json:"zone,omitempty"`
	DotNetRelease int                    `json:"dotNetRelease,omitempty"`
	PendingReboot bool                   `json:"pendingReboot"`
	BootTime      string                 `json:"bootTime,omitempty"`
	SQL           []BlackboxFactsSQL     `json:"sql"`
	Services      []BlackboxFactsService `json:"services"`
	Certificates  []BlackboxFactsCert    `json:"certificates"`

	// Apps, Software, Drivers and ServiceStarts are the "what changed" readings (BL-1671).
	Apps          []blackbox.AppFile          `json:"apps,omitempty"`
	Software      *BlackboxFactsSet           `json:"software,omitempty"`
	Drivers       *BlackboxFactsSet           `json:"drivers,omitempty"`
	ServiceStarts []blackbox.ServiceStartFact `json:"serviceStarts,omitempty"`

	Hotfixes       []string          `json:"hotfixes,omitempty"`
	ScheduledTasks *BlackboxFactsSet `json:"scheduledTasks,omitempty"`
	Firewall       *BlackboxFactsSet `json:"firewall,omitempty"`
	DNS            *BlackboxFactsSet `json:"dns,omitempty"`

	IISBindings *BlackboxFactsSet `json:"iisBindings,omitempty"`
	IISPools    *BlackboxFactsSet `json:"iisPools,omitempty"`

	// Host, Expiry, Platform and Security are the diagnostic batches A, C, D and E (BL-1670, BL-1672 to BL-1674).
	Host     *blackbox.HostFacts     `json:"host,omitempty"`
	Expiry   *blackbox.FactsExpiry   `json:"expiry,omitempty"`
	Platform *blackbox.PlatformFacts `json:"platform,omitempty"`
	Security *blackbox.SecurityFacts `json:"security,omitempty"`

	Unread []string `json:"unread"`
}

// BlackboxFactsChange is one difference between two readings.
type BlackboxFactsChange struct {
	RecordID string    `json:"recordId"`
	T        time.Time `json:"t"`
	Kind     string    `json:"kind,omitempty"`
	What     string    `json:"what"`
	App      string    `json:"app,omitempty"`
	Name     string    `json:"name,omitempty"`
	From     string    `json:"from,omitempty"`
	To       string    `json:"to,omitempty"`
}

// bbFactsIn is what the facts route answers, cut to what the tool keeps.
type bbFactsIn struct {
	Start time.Time     `json:"start"`
	End   time.Time     `json:"end"`
	State BlackboxState `json:"state"`
	Read  struct {
		Files   int               `json:"files"`
		Samples int               `json:"samples"`
		Torn    int               `json:"torn"`
		Dropped []json.RawMessage `json:"dropped"`
		Missing []json.RawMessage `json:"missing"`
	} `json:"read"`
	Facts struct {
		Readings    int                   `json:"readings"`
		Latest      *BlackboxFactsLatest  `json:"latest"`
		Changes     []BlackboxFactsChange `json:"changes"`
		ChangesMore int                   `json:"changesMore"`
	} `json:"facts"`
	Paths   []BlackboxPath `json:"paths"`
	PathsAt *time.Time     `json:"pathsAt"`
}

// BlackboxPath is one watched path: a path of the recorder's fixed list, or "added path N" for one added in the settings.
type BlackboxPath struct {
	Name     string     `json:"name"`
	Exists   bool       `json:"exists"`
	Folder   bool       `json:"folder"`
	Bytes    int64      `json:"bytes"`
	Modified *time.Time `json:"modified,omitempty"`
	Problem  string     `json:"problem,omitempty"`
}

type bbFactsBody struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (b *Bridge) blackboxFacts(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		ID    *string `json:"id"`
		Host  *string `json:"host"`
		Start string  `json:"start"`
		End   string  `json:"end"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	start, end, err := bbParseWindow(args.Start, args.End)
	if err != nil {
		return nil, err
	}
	target, err := b.bbResolve(ctx, args.ID, args.Host, true)
	if err != nil {
		return nil, err
	}
	var in bbFactsIn
	if err := b.bbRequest(ctx, opFacts, target.ID, bbFactsBody{Start: start.UTC(), End: end.UTC()}, &in); err != nil {
		return nil, err
	}
	id := target.ID
	latest := bbCleanFactsLatest(in.Facts.Latest)
	changes := capSlice(in.Facts.Changes, bbFactsMaxChanges)
	out := make([]BlackboxFactsChange, 0, len(changes))
	for _, c := range changes {
		c.T = c.T.UTC()
		c.What, c.Name, c.From, c.To = cleanText(c.What), cleanText(c.Name), cleanText(c.From), cleanText(c.To)
		c.Kind, c.App = cleanText(c.Kind), cleanText(c.App)
		key := c.What + "|" + c.Name
		if c.App != "" {
			key += "|" + c.App
		}
		c.RecordID = bbRecID(id, "fact", c.T, key)
		out = append(out, c)
	}
	paths := append([]BlackboxPath{}, capSlice(in.Paths, bbFactsMaxPaths)...)
	for i := range paths {
		paths[i].Name, paths[i].Problem = cleanText(paths[i].Name), cleanText(paths[i].Problem)
	}
	res := map[string]any{
		"paths": paths, "pathsAt": in.PathsAt,
		"id": id, "start": in.Start.UTC(), "end": in.End.UTC(), "timeZone": "UTC", "readings": in.Facts.Readings,
		"latest": latest, "changes": out, "changesMore": max(in.Facts.ChangesMore, 0), "state": bbCleanState(in.State),
		"read": BlackboxRead{Files: in.Read.Files, Samples: in.Read.Samples, Torn: in.Read.Torn, DroppedCount: len(in.Read.Dropped), MissingCount: len(in.Read.Missing)},
		"note": "Times are RFC3339 UTC. The recorder reads the server facts once an hour, so latest is the newest reading in the window (null when there is none: ask for a longer window) and changes compares each reading with the one before it. A certificate is shown by the first 8 characters of its fingerprint (id), its end date, the days left and a state (ok, ends-soon within 30 days, expired); its subject is never given. Service states are running, stopped, start-pending, stop-pending or other; start modes are auto, manual, disabled or other. A boot time that moves is a restart of the server. Version text, instance and service names come from the monitored host. paths is the newest reading of where the logs and settings files are (size and last write only, never content; pathsAt is its time): the recorder's fixed list by path, and added path N for a path added in its settings; problem unreadable or link means it could not be looked at, which is not the same as missing.",
	}
	if name := b.bbNameOf(target); name != "" {
		res["hostName"] = name
	}
	return res, nil
}

func bbCleanFactsLatest(l *BlackboxFactsLatest) *BlackboxFactsLatest {
	if l == nil {
		return nil
	}
	o := *l
	o.T = o.T.UTC()
	o.OS, o.IIS, o.Zone, o.BootTime = cleanText(o.OS), cleanText(o.IIS), cleanText(o.Zone), cleanText(o.BootTime)
	o.SQL = append([]BlackboxFactsSQL{}, capSlice(l.SQL, bbFactsMaxSQL)...)
	for i := range o.SQL {
		o.SQL[i].Instance, o.SQL[i].Version = cleanText(o.SQL[i].Instance), cleanText(o.SQL[i].Version)
	}
	o.Services = append([]BlackboxFactsService{}, capSlice(l.Services, bbFactsMaxServices)...)
	for i := range o.Services {
		o.Services[i] = BlackboxFactsService{Name: cleanText(o.Services[i].Name), State: cleanText(o.Services[i].State), Start: cleanText(o.Services[i].Start)}
	}
	o.Certificates = append([]BlackboxFactsCert{}, capSlice(l.Certificates, bbFactsMaxCerts)...)
	for i := range o.Certificates {
		c := o.Certificates[i]
		o.Certificates[i] = BlackboxFactsCert{ID: cleanText(c.ID), NotAfter: cleanText(c.NotAfter), DaysLeft: c.DaysLeft, State: cleanText(c.State)}
	}
	o.Apps = append([]blackbox.AppFile(nil), capSlice(l.Apps, bbFactsMaxApps)...)
	for i := range o.Apps {
		a := &o.Apps[i]
		a.App, a.Role, a.Name, a.Version, a.Commit, a.Hash = cleanText(a.App), cleanText(a.Role), cleanText(a.Name), cleanText(a.Version), cleanText(a.Commit), cleanText(a.Hash)
	}
	o.ServiceStarts = append([]blackbox.ServiceStartFact(nil), capSlice(l.ServiceStarts, bbFactsMaxServices)...)
	for i := range o.ServiceStarts {
		s := &o.ServiceStarts[i]
		s.Name, s.Recovery = cleanText(s.Name), cleanText(s.Recovery)
	}
	o.Host, o.Expiry = bbCleanBlock(l.Host), bbCleanBlock(l.Expiry)
	o.Platform, o.Security = bbCleanBlock(l.Platform), bbCleanBlock(l.Security)
	o.Unread = append([]string{}, capSlice(l.Unread, bbFactsMaxUnread)...)
	for i := range o.Unread {
		o.Unread[i] = cleanText(o.Unread[i])
	}
	return &o
}

// bbCleanBlock cleans every text of a facts block the recorder sent and caps its lists. A block that cannot be copied is dropped.
func bbCleanBlock[T any](in *T) *T {
	if in == nil {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return nil
	}
	if raw, err = json.Marshal(bbCleanValue(v)); err != nil {
		return nil
	}
	out := new(T)
	if json.Unmarshal(raw, out) != nil {
		return nil
	}
	return out
}

func bbCleanValue(v any) any {
	switch x := v.(type) {
	case string:
		return cleanText(x)
	case []any:
		x = capSlice(x, bbFactsMaxBlockList)
		for i := range x {
			x[i] = bbCleanValue(x[i])
		}
		return x
	case map[string]any:
		for k := range x {
			x[k] = bbCleanValue(x[k])
		}
		return x
	}
	return v
}
