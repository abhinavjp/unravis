package iislog

import (
	"bytes"
	"hash/maphash"
	"sort"
	"strings"
)

// Per-route counts (BL-800). A route is a method and a path TEMPLATE, never a path: this log belongs to a payroll product, so a
// path can hold an employee's number, name or email, or a token.
//
// A path segment is written as text only when all of these hold, else it becomes {id}:
//   - it is made only of words from a fixed list in this program (routewords.go), or is a version such as v2. A name, a token or a
//     code is not on the list, so it is never text, however often it is requested. Unknown product words are hidden too.
//   - it was seen at that place in at least routeMinSeen successful requests since the recorder started.
//   - the place does not hold many different unknown words (openPlace). Such a place holds names, and a surname can also be a word.
//
// Nothing else of the path is kept. To count different unknown words, a place remembers at most routeMaxOdd hashes under a random
// key that never leaves the process. The query is not in the path column, and a "?" in it ends the path anyway.
//
// Requests answered 3xx (but 304) or 4xx teach nothing: a scanner that tries a thousand addresses must not shape the table.
//
// Everything is bounded: routeMaxNodes places per site, routeMaxDepth segments. What finds no room is counted in Other, so the routes
// and Other always add up to the Stats of the same rounds.
const (
	routeMaxNodes  = 256
	routeMaxDepth  = 8
	routeMaxOdd    = 32
	routeMinOdd    = 8
	routeMinSeen   = 20
	routeMaxText   = 48  // bytes of one segment written as text
	routeIdleTakes = 240 // one hour at 15 s: a place idle this long may be forgotten when the table is full

	routeHidden = "{id}"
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
	s.Stats.Add(o.Stats)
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
	fixed  bool   // a placeholder of this program ({file}, {more}): always written as it is
	kids   map[string]*routeNode
	hidden *routeNode

	seen     uint64 // successful requests to or below this place
	oddSeen  uint64 // of them, those whose next segment was an unknown word
	odd      []uint64
	lastUsed uint64
	methods  []RouteStats // one per method used; zeroed by Take
}

// RouteTable learns the routes of one site and counts requests per route. It is not safe for concurrent use.
type RouteTable struct {
	root  *routeNode
	nodes int
	takes uint64
	seed  maphash.Seed
	other RouteStats
	// noPath: a layout without the cs-uri-stem column was read since the last Take.
	noPath bool
}

// NewRouteTable returns an empty table.
func NewRouteTable() *RouteTable {
	return &RouteTable{root: &routeNode{}, seed: maphash.MakeSeed()}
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

// place walks the path. It returns nil when the table has no room for it.
func (t *RouteTable) place(path []byte, teach bool) *routeNode {
	if i := bytes.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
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
			return t.placeholder(n, routeDeeper)
		}
		if n = t.step(n, seg, len(path) == 0, teach); n == nil {
			return nil
		}
		if teach {
			n.seen++
		}
	}
}

func (t *RouteTable) step(n *routeNode, seg []byte, last, teach bool) *routeNode {
	var buf [routeMaxText]byte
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
		switch kind := classify(seg, low); {
		case kind == segFile && last:
			return t.placeholder(n, routeFile)
		case kind == segWord && teach:
			return t.child(n, string(low), false)
		case kind == segUnknown && teach:
			n.oddSeen++
			if h := maphash.Bytes(t.seed, low); len(n.odd) < routeMaxOdd && !containsHash(n.odd, h) {
				n.odd = append(n.odd, h)
			}
		}
	}
	if n.hidden == nil {
		if n.hidden = t.newNode(n, "", false); n.hidden == nil {
			return nil
		}
	}
	return n.hidden
}

func containsHash(list []uint64, h uint64) bool {
	for _, x := range list {
		if x == h {
			return true
		}
	}
	return false
}

func (t *RouteTable) placeholder(n *routeNode, text string) *routeNode {
	if kid := n.kids[text]; kid != nil {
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

// openPlace says the values at this place look like data, not like parts of the program: at least routeMinOdd different unknown words,
// more than the known ones, in at least one request of twenty. The share keeps a scanner on a site that answers 200 to everything from
// hiding every route.
func (n *routeNode) openPlace() bool {
	return len(n.odd) >= routeMinOdd && (len(n.odd) >= routeMaxOdd || len(n.odd) > len(n.kids)) && n.oddSeen*20 >= n.seen
}

func (n *routeNode) text() string {
	if n.fixed {
		return n.key
	}
	if n.key == "" || n.seen < routeMinSeen || n.parent.openPlace() {
		return routeHidden
	}
	return n.key
}

func (n *routeNode) template() string {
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
	return len(n.kids) != 0 || n.hidden != nil || t.takes-n.lastUsed < routeIdleTakes
}

type segKind uint8

const (
	segData    segKind = iota // a number, a code, an encoded or over-long value
	segUnknown                // letters only, but not words of the list: may be a name
	segWord
	segFile
)

// classify judges one segment. low is the same bytes in lower case; the original case gives the borders of GetEmployeeList.
func classify(seg, low []byte) segKind {
	if len(seg) >= 2 && len(seg) <= 3 && low[0] == 'v' && digits(seg[1:]) {
		return segWord // an API version
	}
	if dot := bytes.LastIndexByte(low, '.'); dot > 0 {
		switch routeExtensions[string(low[dot+1:])] {
		case extStatic:
			return segFile
		case extHandler:
			seg = seg[:dot]
		}
	}
	for _, c := range seg {
		if !letter(c) && c != '-' && c != '_' && c != '.' {
			return segData
		}
	}
	words, own := 0, false
	for len(seg) != 0 {
		if !letter(seg[0]) {
			seg = seg[1:]
			continue
		}
		n := wordLen(seg)
		if n > routeMaxWord {
			return segUnknown
		}
		var buf [routeMaxWord]byte
		for i, c := range seg[:n] {
			buf[i] = c | 0x20
		}
		kind := routeWords[string(buf[:n])]
		if kind == 0 {
			return segUnknown
		}
		own = own || kind == wordAlone
		words++
		seg = seg[n:]
	}
	if words == 0 || words > 6 || !own {
		return segUnknown
	}
	return segWord
}

// wordLen is the length of the first word of a run of letters: "GetList" gives 3, "APIKeys" gives 3, "list" gives 4.
func wordLen(s []byte) int {
	upper := func(i int) bool { return i < len(s) && s[i] >= 'A' && s[i] <= 'Z' }
	lower := func(i int) bool { return i < len(s) && s[i] >= 'a' && s[i] <= 'z' }
	n := 1
	if upper(0) && upper(1) {
		for upper(n) && !lower(n+1) {
			n++
		}
		return n
	}
	for lower(n) {
		n++
	}
	return n
}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func digits(s []byte) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) != 0
}
