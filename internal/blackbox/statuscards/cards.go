// Package statuscards builds the cards of the Blackbox "Open status" screen in Go, from what the dashboard already reports about a Blackbox
// (its list answer and the this-PC scan). The window builds the same cards in web/src/lib/blackboxAreas.ts and blackboxStatus.ts; the words
// are shared with it (words_drift_test.go keeps the two in step). It reads nothing, writes nothing, opens no connection and holds no secret:
// its input has no password field, and its output is words, tones and counts.
package statuscards

import (
	"strings"
	"time"
)

// Tones of a card.
const (
	ToneGood = "good"
	ToneWarn = "warn"
	ToneBad  = "bad"
	ToneIdle = "idle"
)

// The eight areas a person can ask for, plus the ninth card (sites), which has no area word and shows only in the full list.
const (
	AreaRecorder = "recorder"
	AreaSQL      = "sql"
	AreaRedis    = "redis"
	AreaMongo    = "mongo"
	AreaDisk     = "disk"
	AreaGaps     = "gaps"
	AreaTime     = "time"
	AreaFiles    = "files"
	cardSites    = "sites"
)

// Areas lists the eight area words, in card order.
var Areas = []string{AreaRecorder, AreaSQL, AreaRedis, AreaMongo, AreaDisk, AreaGaps, AreaTime, AreaFiles}

// ---- input: the dashboard's own JSON, cut to what the cards need ----

// Item is one Blackbox of GET /api/blackbox.
type Item struct {
	ThisPC      bool        `json:"thisPc"`
	State       State       `json:"state"`
	Facts       *Facts      `json:"facts"`
	Restarting  *Restarting `json:"restarting,omitempty"`
	RestartNote string      `json:"restartNote,omitempty"`
	// Disks is the watched drives and paths, present only when more than the recording drive can be named (FID-22).
	Disks *Disks `json:"disks,omitempty"`
}

// MongoAcceptedRemote says this PC's recorder reads another server's MongoDB over the network (BL-1040). Address is host:port. It never
// holds a login or the pinned IP. TLSMode and AcceptedAt are left out when this app cannot tell them without elevation.
type MongoAcceptedRemote struct {
	Address    string     `json:"address"`
	TLSMode    string     `json:"tlsMode,omitempty"`
	AcceptedAt *time.Time `json:"acceptedAt,omitempty"`
}

// Restarting is the current app-initiated operation on the local recorder.
type Restarting struct {
	Since             time.Time `json:"since"`
	Reason            string    `json:"reason"`
	WaitingForWindows bool      `json:"waitingForWindows"`
	ElapsedSeconds    int       `json:"elapsedSeconds"`
	GraceSeconds      int       `json:"graceSeconds"`
}

const (
	StateRestarting     = "restarting"
	RestartGraceSeconds = 90
)

func (r Restarting) Message() string {
	if r.WaitingForWindows {
		return RestartWindows
	}
	return RestartMessage
}

// State is the recorder state of an item.
type State struct {
	State  string `json:"state"`
	Label  string `json:"label"`
	Tone   string `json:"tone"`
	Detail string `json:"detail"`
}

// Facts is what the recorder reported about itself.
type Facts struct {
	IntervalSeconds          int       `json:"intervalSeconds"`
	EffectiveIntervalSeconds int       `json:"effectiveIntervalSeconds"`
	Files                    int       `json:"files"`
	Gaps                     int       `json:"gaps"`
	Unread                   int       `json:"unread"`
	FreePercent              *float64  `json:"freePercent"`
	KeepDays                 int       `json:"keepDays"`
	MinFreePercent           int       `json:"minFreePercent"`
	SQL                      *SQLFacts `json:"sql"`
}

// SQLFacts is the SQL collector's four-field status.
type SQLFacts struct {
	Enabled  bool       `json:"enabled"`
	State    string     `json:"state"`
	LastOK   *time.Time `json:"lastOK"`
	Failures int        `json:"failures"`
}

// ThisPC is the this-PC scan of the same answer: what the service manager and the recorder itself said about this machine. The scripts it
// also carries are not decoded: the fix scripts come from FixFor.
type ThisPC struct {
	Available  bool        `json:"available"`
	Restarting *Restarting `json:"restarting,omitempty"`
	// MongoAcceptedRemote is set only when the saved Mongo connection is a pinned other server (BL-1040).
	MongoAcceptedRemote *MongoAcceptedRemote `json:"mongoAcceptedRemote,omitempty"`
	Installed           bool                 `json:"installed"`
	Running             bool                 `json:"running"`
	// Folder, Port and Bind are what the installed recorder runs with (GAP-31): the status answer shows them as the recorder service's
	// facts, with the folder cut to its last name and drive letter (never the full path).
	Folder       string `json:"folder"`
	Port         int    `json:"port"`
	Bind         string `json:"bind"`
	SQLInstalled bool   `json:"sqlInstalled"`
	SQLRunning   bool   `json:"sqlRunning"`
	SQLShowGrant bool   `json:"sqlShowGrant"`
	// SQLSignIn and SQLLogin are how the SQL service of the recorder signs in ("windows", "sql" or "none") and the login it uses, as the
	// app's this-PC block has them (FID-24): with a SQL login the grant must name that login, not the recorder's Windows account.
	SQLSignIn       string     `json:"sqlSignIn,omitempty"`
	SQLLogin        string     `json:"sqlLogin,omitempty"`
	RedisState      string     `json:"redisState"`
	RedisSay        string     `json:"redisSay"`
	RedisShowScript bool       `json:"redisShowScript"`
	RedisLastOK     *time.Time `json:"redisLastOK"`
	MongoState      string     `json:"mongoState"`
	MongoSay        string     `json:"mongoSay"`
	MongoShowScript bool       `json:"mongoShowScript"`
	MongoLastOK     *time.Time `json:"mongoLastOK"`
	Settings        *Settings  `json:"settings"`
}

// Settings is what the installed recorder runs with, cut to what the cards show.
type Settings struct {
	MinFreePercent int                         `json:"minFreePercent"`
	Redis          *RedisSettings              `json:"redis"`
	Mongo          *MongoSettings              `json:"mongo"`
	Collectors     map[string]CollectorSetting `json:"collectors"`
	Targets        []Target                    `json:"targets"`
}

// RedisSettings is the Redis choice of the recorder.
type RedisSettings struct {
	Profile string `json:"profile"`
	Port    int    `json:"port"`
}

// MongoSettings is the MongoDB choice of the recorder.
type MongoSettings struct {
	Port int `json:"port"`
}

// CollectorSetting is one collector switched on or off.
type CollectorSetting struct {
	On *bool `json:"on"`
}

// Target is one site or program picked for per-site detail. Only its kind is read.
type Target struct {
	Kind string `json:"kind"`
}

// ---- output ----

// Card is one part of the machine the Blackbox looks at, with what Unravis has read about it.
type Card struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Tone  string `json:"tone"`
	// State is the chip word of the window ("Recording", "Needs access").
	State    string `json:"state"`
	Sub      string `json:"sub,omitempty"`
	Note     string `json:"note"`
	NeedsYou bool   `json:"needsYou"`
	// Button is the label of the window's one button on this card; the command line has no button, and Command says what to run instead.
	Button string `json:"button,omitempty"`
	// Steps and Command are the fix help: what a person does, and the command that prints the script they run. Empty when no script fixes it.
	Steps   []string `json:"steps,omitempty"`
	Command string   `json:"command,omitempty"`
}

// Headline is the one line over the cards. Sub is empty when there is nothing to add.
type Headline struct {
	Tone string `json:"tone"`
	Text string `json:"text"`
	Sub  string `json:"sub,omitempty"`
}

// Build returns the cards of one Blackbox, in the order of the approved screen: Recorder, SQL, Redis, MongoDB, Disk space, Gaps, Time zone, Files,
// then Sites. A part that was not read has no card. pc is the this-PC scan; it is only used when the item is the Blackbox on this PC.
func Build(it Item, pc ThisPC) []Card {
	var s *Settings
	if it.ThisPC {
		s = pc.Settings
	}
	cards := []*Card{recorderCard(it), sqlCard(it, pc), redisCard(it, s, pc), mongoCard(it, s, pc), diskCard(it, s), gapsCard(it), timeCard(), filesCard(it), sitesCard(s)}
	if it.ThisPC && it.State.State == StateRestarting {
		return restartCards(it, cards)
	}
	out := make([]Card, 0, len(cards))
	for _, c := range cards {
		if c == nil {
			continue
		}
		c.Sub, c.Note = clean(c.Sub), clean(c.Note)
		c.NeedsYou = (c.Tone == ToneBad || c.Tone == ToneWarn) && c.ID != cardSites && c.ID != AreaFiles
		out = append(out, *c)
	}
	return out
}

func restartCards(it Item, cards []*Card) []Card {
	message := RestartMessage
	if it.Restarting != nil {
		message = it.Restarting.Message()
	}
	out := []Card{{ID: AreaRecorder, Title: titleRecorder, Tone: ToneIdle, State: RestartHeadline, Note: message}}
	names := []string{titleSQL, titleRedis, titleMongo, titleDisk, titleGaps, titleTime, titleFiles}
	for i, area := range Areas[1:] {
		card := cards[i+1]
		if area != AreaTime && it.Facts == nil {
			out = append(out, Card{ID: area, Title: names[i], Tone: ToneIdle, State: RestartFirstReading, Note: RestartFirstReading})
			continue
		}
		if card == nil {
			continue // a part that was not set up has no card in the normal answer either
		}
		if card.Tone == ToneBad || card.Tone == ToneWarn {
			card.Tone = ToneIdle
		}
		card.Sub, card.Note = clean(card.Sub), clean(card.Note)
		card.Button, card.Command, card.Steps = "", "", nil
		out = append(out, *card)
	}
	if sites := cards[len(cards)-1]; it.Facts != nil && sites != nil {
		out = append(out, *sites)
	}
	return out
}

// Only keeps the card of one area ("" keeps every card). An unknown area keeps none.
func Only(cards []Card, area string) []Card {
	if area == "" {
		return cards
	}
	out := []Card{}
	for _, c := range cards {
		if c.ID == area {
			out = append(out, c)
		}
	}
	return out
}

// ValidArea reports whether a is one of the eight area words.
func ValidArea(a string) bool {
	for _, k := range Areas {
		if a == k {
			return true
		}
	}
	return false
}

// HeadlineOf is the one-line headline over the cards of one Blackbox.
func HeadlineOf(cards []Card, it Item) Headline {
	head := normalHeadline(cards, it)
	if it.ThisPC && it.RestartNote == RestartedMessage {
		head.Sub = RestartedMessage
	}
	return head
}

func normalHeadline(cards []Card, it Item) Headline {
	if it.ThisPC && it.State.State == StateRestarting {
		return Headline{Tone: ToneIdle, Text: cards[0].State, Sub: cards[0].Note}
	}
	if it.ThisPC && it.State.Detail == RestartUnreachable {
		return Headline{Tone: ToneBad, Text: "Recorder Unreachable", Sub: RestartUnreachable}
	}
	var rec *Card
	var need []Card
	for i := range cards {
		if cards[i].ID == AreaRecorder {
			rec = &cards[i]
		}
		if cards[i].NeedsYou {
			need = append(need, cards[i])
		}
	}
	var others []string
	for _, c := range need {
		if c.ID != AreaRecorder {
			others = append(others, c.Title)
		}
	}
	if rec != nil && rec.Tone != ToneGood {
		text := headStopped
		if it.State.State == "running-late" {
			text = headLate
		}
		h := Headline{Tone: rec.Tone, Text: text}
		if len(others) > 0 {
			h.Sub = headAlso(others)
		}
		return h
	}
	if len(need) > 0 {
		tone := ToneWarn
		names := make([]string, len(need))
		for i, c := range need {
			names[i] = c.Title
			if c.Tone == ToneBad {
				tone = ToneBad
			}
		}
		h := Headline{Tone: tone}
		switch len(names) {
		case 1:
			h.Text = headOne(names[0])
		case 2:
			h.Text = headTwo(names[0], names[1])
		default:
			h.Text = headMany(len(names))
		}
		return h
	}
	return Headline{Tone: ToneGood, Text: headFine}
}

// ---- the cards ----

func toneOf(t string) string {
	switch t {
	case ToneGood, ToneWarn, ToneBad:
		return t
	}
	return ToneIdle
}

func recorderCard(it Item) *Card {
	f := it.Facts
	c := &Card{ID: AreaRecorder, Title: titleRecorder}
	switch it.State.State {
	case "running":
		c.Tone, c.State, c.Note = ToneGood, wordRecording, noteRecorderNone
		if f != nil {
			every := f.IntervalSeconds
			if f.EffectiveIntervalSeconds > 0 {
				every = f.EffectiveIntervalSeconds
			}
			c.Note = noteRecorderOn(every)
		}
	case "running-late":
		c.Tone, c.State, c.Note = ToneWarn, wordRunningLate, noteRecorderLate
	case "disk-low":
		c.Tone, c.State, c.Note = ToneBad, wordStoppedDisk, noteRecorderDisk
	case "stopped":
		c.Tone, c.State, c.Note = ToneBad, wordStopped, noteRecorderStop
	default:
		c.Tone, c.State, c.Note = toneOf(it.State.Tone), clean(it.State.Label), clean(it.State.Detail)
		if c.State == "" {
			c.State = wordNotRead
		}
		if c.Note == "" {
			c.Note = noteRecorderNone
		}
		c.State = chip(c.State)
	}
	return c
}

func diskCard(it Item, s *Settings) *Card {
	if it.Facts != nil {
		floor := it.Facts.MinFreePercent
		if s != nil && s.MinFreePercent > 0 {
			floor = s.MinFreePercent
		}
		if c := manyDisksCard(it, floor); c != nil {
			return c
		}
	}
	if it.Facts == nil || it.Facts.FreePercent == nil {
		return nil
	}
	free := *it.Facts.FreePercent
	c := &Card{ID: AreaDisk, Title: titleDisk, Tone: ToneGood, State: wordAllFine}
	switch {
	case it.State.State == "disk-low":
		c.Tone, c.State = ToneBad, wordTooFull
	case free < diskWarnPercent:
		c.Tone, c.State = ToneWarn, wordGettingFull
	}
	c.Note = noteDisk(int(free + 0.5))
	return c
}

func gapsCard(it Item) *Card {
	f := it.Facts
	if f == nil {
		return nil
	}
	if f.Gaps > 0 {
		return &Card{ID: AreaGaps, Title: titleGaps, Tone: ToneIdle, State: wordGapsSome, Note: noteGaps(f.Gaps)}
	}
	return &Card{ID: AreaGaps, Title: titleGaps, Tone: ToneGood, State: wordGapsNone, Note: noteGapsNone}
}

// timeCard names UTC: this build has no local zone to show, and the files keep universal time anyway.
func timeCard() *Card {
	return &Card{ID: AreaTime, Title: titleTime, Tone: ToneGood, State: wordAllFine, Note: noteTime("UTC")}
}

func filesCard(it Item) *Card {
	f := it.Facts
	if f == nil {
		return nil
	}
	if f.Unread > 0 {
		return &Card{ID: AreaFiles, Title: titleFiles, Tone: ToneWarn, State: wordFilesUnread, Note: noteFilesUnread(f.Unread)}
	}
	return &Card{ID: AreaFiles, Title: titleFiles, Tone: ToneGood, State: wordAllFine, Note: noteFiles(f.Files, f.KeepDays)}
}

func sitesCard(s *Settings) *Card {
	if s == nil {
		return nil
	}
	pools := 0
	for _, t := range s.Targets {
		if t.Kind == "appPool" {
			pools++
		}
	}
	services := len(s.Targets) - pools
	if len(s.Targets) == 0 {
		return &Card{ID: cardSites, Title: titleSites, Tone: ToneIdle, State: wordSitesNone, Note: noteSitesNone}
	}
	return &Card{ID: cardSites, Title: titleSites, Tone: ToneGood, State: wordSitesPicked, Note: noteSitesPicked(pools, services)}
}

// when is the time of a last good read, in universal time.
func when(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04") + " UTC"
}

// notKnownCard is a database card of a Blackbox on another server whose status page does not cover it: it says so and gives the admin's steps.
func notKnownCard(kind, title, note string) *Card {
	return &Card{ID: kind, Title: title, Tone: ToneIdle, State: wordNotKnown, Note: note, Steps: adminSteps[kind], Command: fixCommand(kind, "")}
}

func sqlCard(it Item, pc ThisPC) *Card {
	c := sqlCardState(it, pc)
	if c == nil {
		return nil
	}
	// Another server: where the recorder's own page says it is not working, the card says how an admin there sets it up.
	if !it.ThisPC && c.Steps == nil && c.Tone != ToneGood && c.State != wordSQLWaiting && c.State != wordSQLRetrying {
		c.Steps, c.Command = adminSteps[KindSQL], fixCommand(KindSQL, "")
	}
	return c
}

func sqlCardState(it Item, pc ThisPC) *Card {
	var q *SQLFacts
	if it.Facts != nil {
		q = it.Facts.SQL
	}
	local := it.ThisPC && pc.Installed
	if q == nil && !it.ThisPC {
		return notKnownCard(KindSQL, titleSQL, noteNotKnownSQL)
	}
	if q == nil && !local {
		return nil
	}
	base := Card{ID: AreaSQL, Title: titleSQL}
	with := func(tone, state, note, sub string) *Card {
		c := base
		c.Tone, c.State, c.Note, c.Sub = tone, state, note, sub
		return &c
	}
	// The service manager is only read for the recorder on this PC.
	if local && !pc.SQLInstalled {
		return with(ToneIdle, wordSQLOff, noteSQLOff, "")
	}
	if local && pc.SQLInstalled && !pc.SQLRunning {
		c := with(ToneWarn, wordSQLStopped, noteSQLStopped, "")
		c.Steps, c.Command = stepsStopped, fixCommand(KindSQL, WhyStopped)
		return c
	}
	if q == nil {
		return nil
	}
	switch {
	case q.State == "denied" || q.State == "waiting-grant":
		if local {
			c := with(ToneWarn, wordSQLGrant, noteSQLGrant, "")
			if pc.SQLShowGrant {
				c.Steps, c.Command = stepsGrant, fixCommand(KindSQL, WhyGrant)
				if pc.SQLSignIn == "sql" && pc.SQLLogin != "" { // FID-24: the grant names the recorder's SQL login, as the app's grant does
					c.Command += " --login " + loginArg(pc.SQLLogin)
				}
			}
			return c
		}
		return with(ToneWarn, wordSQLGrant, noteSQLGrantRemote, "")
	case q.State == "auto-off":
		if local {
			return with(ToneBad, wordSQLTurnedOff, noteSQLTurnedOff, "")
		}
		return with(ToneBad, wordSQLTurnedOff, noteSQLTurnedOffRemote, "")
	case q.Enabled && q.State == "on" && q.LastOK != nil:
		return with(ToneGood, wordSQLCollecting, noteSQLOn, lastOK(when(q.LastOK)))
	case q.State == "backing-off":
		sub := ""
		if q.LastOK != nil {
			sub = lastOK(when(q.LastOK))
		}
		return with(ToneWarn, wordSQLRetrying, noteSQLRetrying(q.Failures), sub)
	case !q.Enabled && q.State == "off":
		// On this PC the service manager already said it is installed and running, so "not set up" would contradict it.
		if local && pc.SQLInstalled && pc.SQLRunning {
			return with(ToneIdle, wordSQLWaiting, noteSQLRunsOff, "")
		}
		if local {
			return with(ToneIdle, wordSQLOff, noteSQLOff, "")
		}
		return with(ToneIdle, wordSQLOff, noteSQLOffRemote, "")
	}
	return with(ToneIdle, wordSQLWaiting, noteSQLWaiting, "")
}

// kindOf maps a state word of the recorder to a kind of the table; anything not in the map reads as "unknown".
func kindOf(m map[string]string, state string) string {
	if k, ok := m[state]; ok {
		return k
	}
	return "unknown"
}

var redisKinds = map[string]string{
	"ok": "recording", "no-password-needed": "recording", "password-needed": "none", "password-refused": "refused", "down": "down",
	"too-old-for-user": "old", "denied": "denied", "not-trusted": "not-trusted", "not-installed": "not-installed",
}

var mongoKinds = map[string]string{
	"ok": "recording", "no-credential-needed": "recording", "credential-needed": "none", "auth-refused": "refused", "down": "down",
	"wide": "wide", "not-trusted": "not-trusted", "denied": "denied", "not-installed": "not-installed",
}

var kindTone = map[string]string{
	"recording": ToneGood, "none": ToneWarn, "refused": ToneWarn, "denied": ToneWarn, "old": ToneWarn, "wide": ToneWarn, "down": ToneWarn,
	"not-trusted": ToneWarn, "unknown": ToneIdle, "not-installed": ToneIdle,
}

// needsAction are the kinds that ask the person to do something.
func needsAction(kind string) bool {
	switch kind {
	case "none", "refused", "denied", "old", "wide", "down", "not-trusted":
		return true
	}
	return false
}

func redisCard(it Item, s *Settings, pc ThisPC) *Card {
	if !it.ThisPC {
		return notKnownCard(KindRedis, titleRedis, noteNotKnownRedis)
	}
	// The recorder's own report is enough for a card: a recorder with the standard Redis choice saves no Redis block in its settings.
	reported := pc.Installed && pc.RedisState != "" && pc.RedisState != "unknown" && pc.RedisState != "not-installed"
	if (s == nil || s.Redis == nil) && !reported {
		return nil
	}
	if s != nil && s.Collectors["redis.info"].On != nil && !*s.Collectors["redis.info"].On {
		return &Card{ID: AreaRedis, Title: titleRedis, Tone: ToneIdle, State: wordRedisOff, Note: noteRedisOff}
	}
	set, port := "Standard", 6379
	if s != nil && s.Redis != nil {
		if s.Redis.Profile != "" {
			set = chip(s.Redis.Profile)
		}
		if s.Redis.Port > 0 {
			port = s.Redis.Port
		}
	}
	sub := ""
	if s != nil { // with the settings unread, the port and the set are not claimed
		sub = subRedis(port, set)
	}
	if pc.RedisState == "" {
		return &Card{ID: AreaRedis, Title: titleRedis, Tone: ToneIdle, State: wordSetToRecord, Sub: sub, Note: noteRedisSet}
	}
	kind := kindOf(redisKinds, pc.RedisState)
	w := redisWords[kind]
	line := clean(pc.RedisSay)
	if line == "" {
		line = w.line
	}
	c := &Card{ID: AreaRedis, Title: titleRedis, Tone: kindTone[kind], State: w.chip, Sub: joinSub(sub, when(pc.RedisLastOK)), Note: line}
	if needsAction(kind) || kind == "recording" {
		c.Button = w.button
	}
	if needsAction(kind) && pc.RedisShowScript {
		c.Steps, c.Command = stepsRedis, fixCommand(KindRedis, "")
	}
	return c
}

func mongoCard(it Item, s *Settings, pc ThisPC) *Card {
	if !it.ThisPC {
		return notKnownCard(KindMongo, titleMongo, noteNotKnownMongo)
	}
	port := ""
	if s != nil && s.Mongo != nil {
		p := s.Mongo.Port
		if p <= 0 {
			p = 27017
		}
		port = subMongo(p)
	}
	kind := kindOf(mongoKinds, pc.MongoState)
	if kind != "unknown" && kind != "not-installed" {
		w := mongoWords[kind]
		line := clean(pc.MongoSay)
		if line == "" {
			if l, ok := mongoCardLine[kind]; ok {
				line = l
			} else {
				line = w.line
			}
		}
		c := &Card{ID: AreaMongo, Title: titleMongo, Tone: kindTone[kind], State: w.chip, Sub: joinSub(port, when(pc.MongoLastOK)), Note: line}
		if needsAction(kind) || kind == "recording" {
			c.Button = w.button
		}
		if needsAction(kind) && pc.MongoShowScript {
			c.Steps, c.Command = stepsMongo, fixCommand(KindMongo, "")
		}
		return c
	}
	if s == nil || s.Mongo == nil {
		return nil
	}
	return &Card{ID: AreaMongo, Title: titleMongo, Tone: ToneIdle, State: wordSetToRecord, Sub: port, Note: noteMongoSet}
}

// joinSub joins the port line and the last-read line with the window's separator, leaving out an empty part. The last read is a time in UTC.
func joinSub(port, last string) string {
	if last == "" {
		return port
	}
	parts := []string{}
	if port != "" {
		parts = append(parts, port)
	}
	return strings.Join(append(parts, lastOK(last)), " · ")
}
