package iislog

import (
	"bytes"
	"fmt"
	"strings"
)

// Route templates the administrator named in blackbox.json ("iisRouteTemplates"). The strict rules of routes.go hide every word this
// program does not know, so a product's own routes read as /api/{id}/{id}. An administrator who knows the product can write its
// routes down; a request that matches one is stored under exactly that text. Nothing of the request is stored, only the
// administrator's own words.
const (
	// RouteMaxTemplates is the most templates one configuration holds.
	RouteMaxTemplates = 64
	// RouteTemplateMaxLen is the most bytes of one template.
	RouteTemplateMaxLen = 120
)

type namedRoute struct {
	segs []string // lower case; routeHidden stands for any one segment
	node *routeNode
}

// CheckRouteTemplate checks one template and returns it as it is stored: lower case, every {name} written as {id}.
// A template is "/" and 1 to 8 segments, each either a word of letters, digits, ".", "_" and "-" with at least one letter, or a
// placeholder such as {id} that stands for any one segment. It has no query, no "%" and no empty segment, and at least one word.
func CheckRouteTemplate(s string) (string, error) {
	if len(s) < 2 || len(s) > RouteTemplateMaxLen || s[0] != '/' {
		return "", fmt.Errorf("a route template starts with / and is 2 to %d characters long", RouteTemplateMaxLen)
	}
	segs := strings.Split(strings.ToLower(s[1:]), "/")
	if len(segs) > routeMaxDepth {
		return "", fmt.Errorf("a route template has at most %d segments", routeMaxDepth)
	}
	words := 0
	for i, seg := range segs {
		switch {
		case seg == "":
			return "", fmt.Errorf("a route template has no empty segment and does not end with /")
		case seg[0] == '{':
			if !placeholderName(seg) {
				return "", fmt.Errorf("a placeholder is written like {id}: a letter, then up to 19 letters or digits")
			}
			segs[i] = routeHidden
		default:
			letters := false
			for j := 0; j < len(seg); j++ {
				c := seg[j]
				letters = letters || letter(c)
				if !letter(c) && (c < '0' || c > '9') && c != '.' && c != '_' && c != '-' {
					return "", fmt.Errorf("a route template holds only letters, digits, . _ - and {id}; no query, no %% and no spaces")
				}
			}
			if !letters || len(seg) > routeMaxText {
				return "", fmt.Errorf("a word of a route template has at least one letter and at most %d characters", routeMaxText)
			}
			words++
		}
	}
	if words == 0 {
		return "", fmt.Errorf("a route template names at least one word")
	}
	return "/" + strings.Join(segs, "/"), nil
}

func placeholderName(seg string) bool {
	if len(seg) < 3 || len(seg) > 22 || seg[len(seg)-1] != '}' || !letter(seg[1]) {
		return false
	}
	for _, c := range []byte(seg[1 : len(seg)-1]) {
		if !letter(c) && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// CheckRouteTemplates checks a whole list and returns it as it is stored. The error names the entry.
func CheckRouteTemplates(list []string) ([]string, error) {
	if len(list) > RouteMaxTemplates {
		return nil, fmt.Errorf("at most %d route templates", RouteMaxTemplates)
	}
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for i, s := range list {
		norm, err := CheckRouteTemplate(s)
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", i+1, err)
		}
		if seen[norm] {
			return nil, fmt.Errorf("entry %d says the same as an earlier one", i+1)
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out, nil
}

// namedPlace returns the place of the first template the path matches, nil when it matches none.
func (t *RouteTable) namedPlace(path []byte) *routeNode {
	var segs [routeMaxDepth][]byte
	n := 0
	for len(path) != 0 {
		if path[0] == '/' {
			path = path[1:]
			continue
		}
		if n == len(segs) {
			return nil
		}
		end := bytes.IndexByte(path, '/')
		if end < 0 {
			end = len(path)
		}
		segs[n], path = path[:end], path[end:]
		n++
	}
next:
	for i := range t.named {
		r := &t.named[i]
		if len(r.segs) != n {
			continue
		}
		for j, want := range r.segs {
			if want != routeHidden && !equalLower(segs[j], want) {
				continue next
			}
		}
		return r.node
	}
	return nil
}

// equalLower says got is want in any case. want is lower case.
func equalLower(got []byte, want string) bool {
	if len(got) != len(want) {
		return false
	}
	for i, c := range got {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != want[i] {
			return false
		}
	}
	return true
}

// ShownRoute is what a reader may repeat of a stored route. A route that is one of named (as CheckRouteTemplates returned them) is
// repeated as it is. Any other is held to the rules of routes.go, segment by segment, and a segment that this program would not
// have written is replaced by its placeholder. So a recording that was changed by hand cannot make a reader show a name.
func ShownRoute(route string, named []string) string {
	for _, n := range named {
		if n == route {
			return route
		}
	}
	if len(route) < 2 || route[0] != '/' {
		return "/"
	}
	segs := strings.Split(route[1:], "/")
	if len(segs) > routeMaxDepth+1 {
		segs = segs[:routeMaxDepth+1]
	}
	closed := false
	for i, seg := range segs {
		last := i == len(segs)-1
		ok := false
		switch {
		case i == routeMaxDepth:
			seg = routeDeeper
			ok = true
		case seg == routeApp:
			ok = i == 0
		case seg == routeHidden:
			ok = i > 0
		case seg == routeFile:
			ok = last
		case len(seg) <= routeMaxText && seg == strings.ToLower(seg):
			parent := ""
			if i > 0 {
				parent = segs[i-1]
			}
			ok = classify([]byte(seg), i, parent, closed) == segWord
		}
		switch {
		case ok:
		case i == 0:
			seg = routeApp
		default:
			seg = routeHidden
		}
		segs[i] = seg
		closed = seg != routeHidden && seg != routeApp && hasNoun([]byte(seg))
	}
	return "/" + strings.Join(segs, "/")
}
