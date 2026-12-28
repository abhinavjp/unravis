package iislog

import (
	"bytes"
	"sort"
	"strings"
)

// Per-route counts (BL-800). A route is a method and a path TEMPLATE, never a path: this log belongs to a payroll product, so a
// path can hold an employee's number, name or email, a client's name, or a token.
//
// What a route may say is decided by rules that hold for every request, not by how often something was seen:
//   - A segment is text only when all of it is made of words from one list in this program (routewords.go), which holds no plausible
//     name. Anything else is {id}, however often it is requested. Unknown product words are hidden too.
//   - The first segment is text only when it is one of routeRoots or a version; else it is {app}.
//   - A version (v1 to v99) is text only as the first segment or directly after one of routeVersioned, such as api.
//   - A place directly after a collection noun (employees, clients, ...) is closed: it shows only routeVerbs, else {id}.
//   - A place that has taken one value that is not made of listed words (a number, an encoded value, an email, an unknown word) is closed
//     in the same way, for as long as the process lives.
//   - A listed word is held back until it was asked for routeMinSeen times and its place routeMinPlace times, successfully.
//   - A request that matches a template the administrator named in blackbox.json is stored under that template, as written
//     (routenamed.go). That is the administrator's own choice of words.
//
// ShownRoute applies the same rules to a stored route, so the reader does not have to trust a recording.
//
// Nothing else of the path is kept. The query is not in the path column, and a "?" in it ends the path anyway.
//
// Requests answered 3xx (but 304) or 4xx teach nothing and never add a place: they are counted where a place already exists, else in
// Other. A scanner that tries a thousand addresses must not shape or fill the table.
//
// Everything is bounded: routeMaxNodes places per site, routeMaxDepth segments. What finds no room is counted in Other, so the routes
// and Other always add up to the Stats of the same rounds.
const (
	routeMaxNodes  = 256
	routeMaxDepth  = 8
	routeMinSeen   = 20
	routeMinPlace  = 60
	routeMaxText   = 48  // bytes of one segment written as text
	routeIdleTakes = 240 // one hour at 15 s: a place idle this long may be forgotten when the table is full

	routeHidden = "{id}"
	routeApp    = "{app}"
	routeFile   = "{file}"
	routeDeeper = "{more}"
)

// RouteStats is what one route did in the rounds since the last Take. Its Stats use the same rules as the site's. SlowMs is the total
// time-taken of the requests slower than one second.
type RouteStats struct {
	Method string
	Route  string
	Stats
	SlowMs uint64
}

func (s *RouteStats) add(o *RouteStats) {
	s.Add(o.Stats)
	s.SlowMs += o.SlowMs
}

func (s *RouteStats) count(status, ms uint32, timed bool) {
	s.observe(status, ms, timed)
	if timed && ms > 1000 {
		s.SlowMs += uint64(ms)
	}
}

// routeNode is one place in the tree of paths.
type routeNode struct {
	parent *routeNode
	key    string // the lower-case word; "" for the place of hidden values
	fixed  bool   // a placeholder of this program ({app}, {file}, {more}): always written as it is
	named  string // a template the administrator named: written as it is, and not part of the tree
	kids   map[string]*routeNode
	hidden *routeNode

	seen  uint64 // successful requests to or below this place
	below uint64 // of them, those that went on to a next segment
	// closed: the next segment is a member of a collection or has been a value once. It never opens again.
	closed   bool
	lastUsed uint64
	methods  []RouteStats // one per method used; zeroed by Take
}

// RouteTable learns the routes of one site and counts requests per route. It is not safe for concurrent use.
type RouteTable struct {
	root  *routeNode
	named []namedRoute
	nodes int
	takes uint64
	other RouteStats
	// noPath: a layout without the cs-uri-stem column was read since the last Take.
	noPath bool
}

// NewRouteTable returns an empty table. templates are the routes the administrator named, as CheckRouteTemplates returned them; a
// template that does not pass that check is left out.
func NewRouteTable(templates ...string) *RouteTable {
	t := &RouteTable{root: &routeNode{}}
	for _, text := range templates {
		if norm, err := CheckRouteTemplate(text); err == nil && len(t.named) < RouteMaxTemplates {
			t.named = append(t.named, namedRoute{segs: strings.Split(norm[1:], "/"), node: &routeNode{named: norm}})
		}
	}
	return t
}

var routeMethods = [...]string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

func routeMethod(m []byte) string {
	for _, known := range routeMethods {
		if string(m) == known {
			return known
		}
	}
	if len(m) == 0 {
		return "ANY" // the log has no cs-method column
	}
	return "OTHER"
}

// observe counts one request that the site's Stats also counted. known is false when the path column could not be trusted.
func (t *RouteTable) observe(method, path []byte, known bool, status, ms uint32, timed bool) {
	if !known {
		t.other.count(status, ms, timed)
		return
	}
	n := t.place(path, status/100 == 2 || status == 304 || status/100 == 5)
	if n == nil {
		t.other.count(status, ms, timed)
		return
	}
	n.lastUsed = t.takes
	name := routeMethod(method)
	for i := range n.methods {
		if n.methods[i].Method == name {
			n.methods[i].count(status, ms, timed)
			return
		}
	}
	n.methods = append(n.methods, RouteStats{Method: name})
	n.methods[len(n.methods)-1].count(status, ms, timed)
}

// place walks the path. It returns nil when the table has no place for it.
func (t *RouteTable) place(path []byte, teach bool) *routeNode {
	if i := bytes.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if len(t.named) != 0 {
		if n := t.namedPlace(path); n != nil {
			return n
		}
	}
	n := t.root
	if teach {
		n.seen++
	}
	for depth := 0; ; depth++ {
		for len(path) != 0 && path[0] == '/' {
			path = path[1:]
		}
		if len(path) == 0 {
			return n
		}
		seg := path
		if i := bytes.IndexByte(path, '/'); i >= 0 {
			seg, path = path[:i], path[i:]
		} else {
			path = nil
		}
		if depth == routeMaxDepth {
			return t.placeholder(n, routeDeeper, teach)
		}
		if n = t.step(n, seg, depth, len(bytes.TrimLeft(path, "/")) == 0, teach); n == nil {
			return nil
		}
		if teach {
			n.seen++
		}
	}
}

// step goes from n to the place of the next segment. Only a request that teaches adds a place or closes one.
func (t *RouteTable) step(n *routeNode, seg []byte, depth int, last, teach bool) *routeNode {
	if teach {
		n.below++
	}
	var buf [routeMaxText]byte
	kind := segData
	if len(seg) <= len(buf) {
		low := buf[:len(seg)]
		for i, c := range seg {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			low[i] = c
		}
		if kid := n.kids[string(low)]; kid != nil && !kid.fixed {
			return kid
		}
		switch kind = classify(low, depth, n.key, n.closed); {
		case kind == segFile && last:
			return t.placeholder(n, routeFile, teach)
		case kind == segWord && teach:
			kid := t.child(n, string(low), false)
			if kid != nil {
				kid.closed = hasNoun(low)
			}
			return kid
		}
	}
	if depth == 0 {
		return t.placeholder(n, routeApp, teach)
	}
	if teach && kind != segWord && kind != segOther {
		n.closed = true
	}
	if n.hidden == nil && teach {
		n.hidden = t.newNode(n, "", false)
	}
	return n.hidden
}

func (t *RouteTable) placeholder(n *routeNode, text string, teach bool) *routeNode {
	if kid := n.kids[text]; kid != nil || !teach {
		return kid
	}
	return t.child(n, text, true)
}

func (t *RouteTable) child(n *routeNode, key string, fixed bool) *routeNode {
	kid := t.newNode(n, key, fixed)
	if kid == nil {
		return nil
	}
	if n.kids == nil {
		n.kids = map[string]*routeNode{}
	}
	n.kids[key] = kid
	return kid
}

func (t *RouteTable) newNode(parent *routeNode, key string, fixed bool) *routeNode {
	if t.nodes >= routeMaxNodes {
		return nil
	}
	t.nodes++
	return &routeNode{parent: parent, key: key, fixed: fixed, lastUsed: t.takes}
}

// text is what the place may say. The rules are the ones of the file header, read from the tree as it is now: a word that was shown
// is hidden again as soon as its place closes.
func (n *routeNode) text() string {
	if n.fixed {
		return n.key
	}
	p := n.parent
	switch {
	case n.key == "" || n.seen < routeMinSeen:
	case p.parent == nil:
		return n.key // only a root or a version gets a place of its own here
	case p.closed && routeVerbs[n.key], !p.closed && p.below >= routeMinPlace:
		return n.key
	}
	if p.parent == nil {
		return routeApp
	}
	return routeHidden
}

func (n *routeNode) template() string {
	if n.named != "" {
		return n.named
	}
	if n.parent == nil {
		return "/"
	}
	var parts [routeMaxDepth + 1]string
	i := len(parts)
	for ; n.parent != nil; n = n.parent {
		i--
		parts[i] = n.text()
	}
	return "/" + strings.Join(parts[i:], "/")
}

type routeKey struct{ method, route string }

// Take returns the counts since the last Take and starts again from zero; what was learnt about the paths stays. At most limit routes
// come back, picked in turn from the three orders a reader ranks by (slow time, server errors, requests); the rest is added to other.
// noPath says the log had no path column, so everything is in other.
func (t *RouteTable) Take(limit int) (routes []RouteStats, other RouteStats, noPath bool) {
	byKey := map[routeKey]int{}
	for i := range t.named {
		t.collect(t.named[i].node, byKey, &routes)
	}
	t.collect(t.root, byKey, &routes)
	other, noPath = t.other, t.noPath
	t.other, t.noPath = RouteStats{}, false
	if len(routes) > limit {
		routes = keepTop(routes, limit, &other)
	}
	sort.Slice(routes, func(i, j int) bool { return routeLess(&routes[i], &routes[j], (*RouteStats).requests) })
	for i := range routes {
		routes[i].fillPercentiles()
	}
	other.fillPercentiles()
	if t.nodes >= routeMaxNodes {
		t.forget(t.root)
	}
	t.takes++
	return routes, other, noPath
}

func (s *RouteStats) fillPercentiles() {
	s.P50Ms, s.P95Ms, s.P99Ms = s.percentile(50), s.percentile(95), s.percentile(99)
}

func (t *RouteTable) collect(n *routeNode, byKey map[routeKey]int, out *[]RouteStats) {
	if n.lastUsed == t.takes {
		route := ""
		for i := range n.methods {
			m := &n.methods[i]
			if m.Requests == 0 {
				continue
			}
			if route == "" {
				route = n.template()
			}
			key := routeKey{m.Method, route}
			at, ok := byKey[key]
			if !ok {
				at = len(*out)
				byKey[key] = at
				*out = append(*out, RouteStats{Method: m.Method, Route: route})
			}
			(*out)[at].add(m)
			*m = RouteStats{Method: m.Method}
		}
	}
	for _, kid := range n.kids {
		t.collect(kid, byKey, out)
	}
	if n.hidden != nil {
		t.collect(n.hidden, byKey, out)
	}
}

func (s *RouteStats) requests() uint64 { return s.Requests }
func (s *RouteStats) errors() uint64   { return s.Status5xx }
func (s *RouteStats) slow() uint64     { return s.SlowMs }

func routeLess(a, b *RouteStats, by func(*RouteStats) uint64) bool {
	if x, y := by(a), by(b); x != y {
		return x > y
	}
	if a.Requests != b.Requests {
		return a.Requests > b.Requests
	}
	if a.Route != b.Route {
		return a.Route < b.Route
	}
	return a.Method < b.Method
}

func keepTop(routes []RouteStats, limit int, other *RouteStats) []RouteStats {
	orders := [3][]int{}
	for k, by := range []func(*RouteStats) uint64{(*RouteStats).slow, (*RouteStats).errors, (*RouteStats).requests} {
		order := make([]int, len(routes))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool { return routeLess(&routes[order[i]], &routes[order[j]], by) })
		orders[k] = order
	}
	keep := make([]bool, len(routes))
	for i, kept := 0, 0; i < len(routes) && kept < limit; i++ {
		for _, order := range orders {
			if at := order[i]; !keep[at] && kept < limit {
				keep[at] = true
				kept++
			}
		}
	}
	out := make([]RouteStats, 0, limit)
	for i := range routes {
		if keep[i] {
			out = append(out, routes[i])
		} else {
			other.add(&routes[i])
		}
	}
	return out
}

// forget drops places nobody asked for in the last hour, leaves first, and says whether n is still used itself.
func (t *RouteTable) forget(n *routeNode) bool {
	for key, kid := range n.kids {
		if !t.forget(kid) {
			delete(n.kids, key)
			t.nodes--
		}
	}
	if n.hidden != nil && !t.forget(n.hidden) {
		n.hidden = nil
		t.nodes--
	}
	// A place that a value closed is kept: forgetting it would open it again.
	return len(n.kids) != 0 || n.hidden != nil || t.takes-n.lastUsed < routeIdleTakes || (n.closed && !hasNoun([]byte(n.key)))
}

type segKind uint8

const (
	segData  segKind = iota // not made of listed words: a number, a code, a name, an encoded or over-long value
	segOther                // listed words that may not be shown at this place (not a root, not a verb): no value, but hidden
	segWord
	segFile
)

// classify judges one lower-case segment at a depth. parent is the text of the segment before it, and closed
// says its place shows only routeVerbs.
func classify(low []byte, depth int, parent string, closed bool) segKind {
	if depth == 0 {
		closed = false
	}
	if len(low) >= 2 && len(low) <= 3 && low[0] == 'v' && digits(low[1:]) {
		if depth == 0 || (routeVersioned[parent] && !closed) {
			return segWord // an API version
		}
		return segData
	}
	name := low
	if dot := bytes.LastIndexByte(low, '.'); dot > 0 {
		switch routeExtensions[string(low[dot+1:])] {
		case extStatic:
			return segFile
		case extHandler:
			name = low[:dot]
		}
	}
	switch {
	case closed:
		if routeVerbs[string(low)] {
			return segWord
		}
		return segData
	case !listedWords(name):
		return segData
	case depth == 0 && !routeRoots[string(name)]:
		return segOther
	}
	return segWord
}

// listedWords says s is made only of words of the list, joined directly or by "-", "_" or ".". It tries every way to cut s, so
// "getpayrunsummary" passes and no letter is left over.
func listedWords(s []byte) bool {
	any := false
	for len(s) != 0 {
		if c := s[0]; c == '-' || c == '_' || c == '.' {
			s = s[1:]
			continue
		}
		n := 0
		for n < len(s) && letter(s[n]) {
			n++
		}
		if n == 0 || !cutsIntoWords(s[:n]) {
			return false
		}
		any, s = true, s[n:]
	}
	return any
}

func cutsIntoWords(run []byte) bool {
	var ok [routeMaxText + 1]bool
	if len(run) > routeMaxText {
		return false
	}
	ok[0] = true
	for i := 0; i < len(run); i++ {
		if !ok[i] {
			continue
		}
		for j := i + 2; j <= len(run) && j-i <= routeMaxWord; j++ {
			if !ok[j] && routeWords[string(run[i:j])] {
				ok[j] = true
			}
		}
	}
	return ok[len(run)]
}

func letter(c byte) bool { return c >= 'a' && c <= 'z' }

func digits(s []byte) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) != 0
}
