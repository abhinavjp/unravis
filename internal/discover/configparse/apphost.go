package configparse

import (
	"encoding/xml"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Site is what an extractor keeps of one IIS site. Empty fields were not set on
// the site (inherit the defaults). Values are raw: the caller runs them through
// the path checks.
type Site struct {
	ID string // digits only
	// Name is the site's name in the configuration (system.applicationHost/sites/site@name),
	// cleaned by cleanSiteName: printable characters only, at most maxSiteName
	// bytes. Empty when the site has no usable name; it is never the id.
	Name      string
	LogDir    string // system.applicationHost/sites/site/logFile@directory
	LogFormat string // logFile@logFormat
	FrebDir   string // traceFailedRequestsLogging@directory
	// AppPaths are the physical paths of the site's applications, kept only to
	// find each web.config. At most maxApps.
	AppPaths []string
	// Pools are the names of the application pools the site's applications run
	// in, in the order met, without repeats: each application's applicationPool,
	// or the site's applicationDefaults applicationPool for an application that
	// names none. A name that fails plainName is left out. At most maxSitePools.
	Pools []string
}

// Pool is an application pool's name and .NET CLR version. Identity, password
// and every other setting are dropped.
type Pool struct {
	Name           string
	RuntimeVersion string // "v4.0", "v2.0" or "" for no managed code
}

// AppHost is everything kept from applicationHost.config.
type AppHost struct {
	Sites []Site
	Pools []Pool
	// siteDefaults values.
	DefaultLogDir    string
	DefaultLogFormat string
	DefaultFrebDir   string
	// Dropped counts entries left out: a site whose id is not a plain number, a
	// pool with an unusable name, or an entry beyond a cap.
	Dropped int
}

const (
	maxSites = 2048
	maxApps  = 32
	maxPools = 1024
	// maxSitePools caps the pool names kept for one site.
	maxSitePools = 16
	// maxSiteName is the longest site name kept, in bytes. The Blackbox recorder
	// keeps the same length (iisLogMaxName in internal/blackbox/iislog.go).
	maxSiteName = 64
)

func join(base []string, more ...string) []string {
	return append(append([]string(nil), base...), more...)
}

var (
	pathSites    = []string{"configuration", "system.applicationHost", "sites"}
	pathPools    = []string{"configuration", "system.applicationHost", "applicationPools"}
	pathSite     = join(pathSites, "site")
	pathDefaults = join(pathSites, "siteDefaults")
	pathPoolAdd  = join(pathPools, "add")
	pathSiteApp  = join(pathSite, "application")
	pathSiteAppD = join(pathSite, "applicationDefaults")
	pathSiteLog  = join(pathSite, "logFile")
	pathSiteFreb = join(pathSite, "traceFailedRequestsLogging")
	pathSiteVDir = join(pathSite, "application", "virtualDirectory")
	pathDefLog   = join(pathDefaults, "logFile")
	pathDefFreb  = join(pathDefaults, "traceFailedRequestsLogging")
)

// ParseAppHost reads applicationHost.config and keeps only: each site's id and
// name, logFile directory and format, traceFailedRequestsLogging directory, the
// physical path of each application root and the names of the application pools
// its applications use; the siteDefaults logFile directory and format and
// traceFailedRequestsLogging directory; and each application pool's name and
// managedRuntimeVersion. Site names and pool names are configuration names, not
// request data. Bindings, host names, application paths and names, identities,
// passwords, connection strings and every other attribute are read past and
// dropped.
func ParseAppHost(r io.Reader) (*AppHost, error) {
	ah := &AppHost{}
	cur := -1 // index into ah.Sites of the site being read, -1 when it was dropped
	// siteState holds what is only known once a site has been read in full: the
	// applicationDefaults element can come after the applications it fills in.
	type siteState struct {
		defPool      string // applicationDefaults@applicationPool, when plainName
		needsDefault bool   // an application named no pool of its own
	}
	var state []siteState
	err := scan(r, func(path []string, attrs []xml.Attr) {
		switch {
		case pathIs(path, pathSite...):
			cur = -1
			id := attr(attrs, "id")
			if !plainID(id) || len(ah.Sites) >= maxSites {
				ah.Dropped++
				return
			}
			ah.Sites = append(ah.Sites, Site{ID: id, Name: cleanSiteName(attr(attrs, "name"))})
			state = append(state, siteState{})
			cur = len(ah.Sites) - 1
		case pathIs(path, pathSiteApp...):
			if cur < 0 {
				return
			}
			switch pool := attr(attrs, "applicationPool"); {
			case pool == "":
				state[cur].needsDefault = true
			case plainName(pool):
				ah.Sites[cur].Pools = addPool(ah.Sites[cur].Pools, pool)
			}
		case pathIs(path, pathSiteAppD...):
			if cur < 0 {
				return
			}
			if pool := attr(attrs, "applicationPool"); plainName(pool) {
				state[cur].defPool = pool
			}
		case pathIs(path, pathSiteLog...):
			if cur < 0 {
				return
			}
			dir, format := logAttrs(attrs)
			if dir != "" {
				ah.Sites[cur].LogDir = dir
			}
			if format != "" {
				ah.Sites[cur].LogFormat = format
			}
		case pathIs(path, pathSiteFreb...):
			if cur < 0 {
				return
			}
			if dir := attr(attrs, "directory"); dir != "" {
				ah.Sites[cur].FrebDir = clip(dir)
			}
		case pathIs(path, pathSiteVDir...):
			if cur < 0 || len(ah.Sites[cur].AppPaths) >= maxApps {
				return
			}
			var vpath, phys string
			for _, a := range attrs {
				switch a.Name.Local {
				case "path":
					vpath = a.Value
				case "physicalPath":
					phys = a.Value
				}
			}
			if vpath == "/" && phys != "" {
				ah.Sites[cur].AppPaths = append(ah.Sites[cur].AppPaths, clip(phys))
			}
		case pathIs(path, pathDefLog...):
			dir, format := logAttrs(attrs)
			if dir != "" {
				ah.DefaultLogDir = dir
			}
			if format != "" {
				ah.DefaultLogFormat = format
			}
		case pathIs(path, pathDefFreb...):
			if dir := attr(attrs, "directory"); dir != "" {
				ah.DefaultFrebDir = clip(dir)
			}
		case pathIs(path, pathPoolAdd...):
			var name, rt string
			for _, a := range attrs {
				switch a.Name.Local {
				case "name":
					name = a.Value
				case "managedRuntimeVersion":
					rt = a.Value
				}
			}
			if !plainName(name) || len(ah.Pools) >= maxPools {
				ah.Dropped++
				return
			}
			if len(rt) > 16 || (rt != "" && !plainName(rt)) {
				rt = ""
			}
			ah.Pools = append(ah.Pools, Pool{Name: name, RuntimeVersion: rt})
		}
	})
	if err != nil {
		return nil, err
	}
	for i, st := range state {
		if st.needsDefault && st.defPool != "" {
			ah.Sites[i].Pools = addPool(ah.Sites[i].Pools, st.defPool)
		}
	}
	return ah, nil
}

// addPool appends name unless it is already there or the cap is reached.
func addPool(pools []string, name string) []string {
	if len(pools) >= maxSitePools {
		return pools
	}
	for _, p := range pools {
		if p == name {
			return pools
		}
	}
	return append(pools, name)
}

// cleanSiteName keeps a site name readable and short: printable characters
// only (anything else becomes "?"), at most maxSiteName bytes, cut on a
// character boundary. It is the rule of cleanIISSiteName in internal/blackbox
// (copied, because discover does not import blackbox), so the import findings
// and the recorder show one name for one site. A name that is empty, or only
// white space, gives "".
func cleanSiteName(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if !unicode.IsPrint(r) || r == utf8.RuneError {
			r = '?'
		}
		if b.Len()+utf8.RuneLen(r) > maxSiteName {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func logAttrs(attrs []xml.Attr) (dir, format string) {
	for _, a := range attrs {
		switch a.Name.Local {
		case "directory":
			dir = clip(a.Value)
		case "logFormat":
			format = a.Value
			if len(format) > 32 {
				format = Overlong
			}
		}
	}
	return dir, format
}

func attr(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// plainID is a site id: one to ten digits.
func plainID(s string) bool {
	if len(s) == 0 || len(s) > 10 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// plainName is a pool name or version: 1 to 128 characters, none a control
// character.
func plainName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == 0xFFFD {
			return false
		}
	}
	return strings.TrimSpace(s) != ""
}
