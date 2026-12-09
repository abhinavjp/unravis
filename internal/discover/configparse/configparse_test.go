package configparse_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"api-audit-explorer/internal/discover/configparse"
)

// Synthetic applicationHost.config. SENTINEL-7f3a sits in every place a real
// config keeps a secret or a host name, and in the attributes the extractor
// does not keep. The marker must never reach the result.
const appHostXML = `<?xml version="1.0" encoding="UTF-8"?>
<configuration>
  <connectionStrings>
    <add name="db" connectionString="Server=203.0.113.5;User Id=sa;Password=SENTINEL-7f3a" />
  </connectionStrings>
  <system.applicationHost>
    <applicationPools>
      <add name="DefaultAppPool" managedRuntimeVersion="v4.0" />
      <add name="pool-a" managedRuntimeVersion="v2.0">
        <processModel identityType="SpecificUser" userName="SENTINEL-7f3a-user" password="SENTINEL-7f3a" />
      </add>
      <add name="pool-b" managedRuntimeVersion="" />
      <add name="bad&#9;name" managedRuntimeVersion="v4.0" />
    </applicationPools>
    <sites>
      <site name="web-a" id="1" serverAutoStart="SENTINEL-7f3a">
        <application path="/" applicationPool="pool-a">
          <virtualDirectory path="/" physicalPath="%SystemDrive%\inetpub\wwwroot\web-a" userName="SENTINEL-7f3a" password="SENTINEL-7f3a" />
          <virtualDirectory path="/static" physicalPath="D:\Static\SENTINEL-7f3a" />
        </application>
        <bindings>
          <binding protocol="https" bindingInformation="198.51.100.7:443:web-a.example.test" sslFlags="SENTINEL-7f3a" />
        </bindings>
        <logFile directory="D:\Logs\IIS" logFormat="W3C" />
        <traceFailedRequestsLogging directory="D:\Logs\Traces" enabled="true" />
      </site>
      <site name="web-b" id="2" serverAutoStart="true">
        <application path="/" applicationPool="DefaultAppPool">
          <virtualDirectory path="/" physicalPath="D:\Sites\web-b" />
        </application>
        <bindings>
          <binding protocol="http" bindingInformation="*:80:web-b.example.test" />
        </bindings>
      </site>
      <site name="no-id" id="SENTINEL-7f3a">
        <logFile directory="D:\Logs\Nope" />
      </site>
      <siteDefaults>
        <logFile logFormat="W3C" directory="%SystemDrive%\inetpub\logs\LogFiles" />
        <traceFailedRequestsLogging directory="%SystemDrive%\inetpub\logs\FailedReqLogFiles" />
      </siteDefaults>
      <applicationDefaults applicationPool="DefaultAppPool" />
    </sites>
  </system.applicationHost>
  <location path="web-a">
    <system.webServer>
      <aspNetCore processPath="dotnet" arguments="web.dll --key SENTINEL-7f3a" />
    </system.webServer>
  </location>
</configuration>`

func TestParseAppHost(t *testing.T) {
	ah, err := configparse.ParseAppHost(strings.NewReader(appHostXML))
	if err != nil {
		t.Fatal(err)
	}
	if len(ah.Sites) != 2 {
		t.Fatalf("sites = %d, want 2 (the site with a non-numeric id is dropped)", len(ah.Sites))
	}
	s1, s2 := ah.Sites[0], ah.Sites[1]
	if s1.Name != "web-a" || s2.Name != "web-b" {
		t.Errorf("site names = %q, %q", s1.Name, s2.Name)
	}
	if fmt.Sprint(s1.Pools) != "[pool-a]" || fmt.Sprint(s2.Pools) != "[DefaultAppPool]" {
		t.Errorf("site pools = %v, %v", s1.Pools, s2.Pools)
	}
	if s1.ID != "1" || s1.LogDir != `D:\Logs\IIS` || s1.LogFormat != "W3C" || s1.FrebDir != `D:\Logs\Traces` {
		t.Errorf("site 1 = %+v", s1)
	}
	if len(s1.AppPaths) != 1 || s1.AppPaths[0] != `%SystemDrive%\inetpub\wwwroot\web-a` {
		t.Errorf("site 1 app paths = %v, want the root application only", s1.AppPaths)
	}
	if s2.ID != "2" || s2.LogDir != "" || len(s2.AppPaths) != 1 {
		t.Errorf("site 2 = %+v", s2)
	}
	if ah.DefaultLogDir != `%SystemDrive%\inetpub\logs\LogFiles` || ah.DefaultLogFormat != "W3C" ||
		ah.DefaultFrebDir != `%SystemDrive%\inetpub\logs\FailedReqLogFiles` {
		t.Errorf("defaults = %q %q %q", ah.DefaultLogDir, ah.DefaultLogFormat, ah.DefaultFrebDir)
	}
	want := []configparse.Pool{{Name: "DefaultAppPool", RuntimeVersion: "v4.0"}, {Name: "pool-a", RuntimeVersion: "v2.0"}, {Name: "pool-b", RuntimeVersion: ""}}
	if fmt.Sprint(ah.Pools) != fmt.Sprint(want) {
		t.Errorf("pools = %v, want %v", ah.Pools, want)
	}
	if ah.Dropped != 2 {
		t.Errorf("dropped = %d, want 2 (one site, one pool)", ah.Dropped)
	}
}

func TestParseAppHostKeepsNoSecrets(t *testing.T) {
	ah, err := configparse.ParseAppHost(strings.NewReader(appHostXML))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(ah)
	for _, s := range []string{string(b), fmt.Sprintf("%+v", ah), fmt.Sprintf("%#v", ah)} {
		for _, bad := range []string{"SENTINEL", "198.51.100", "web-a.example", "203.0.113", "sa;"} {
			if strings.Contains(s, bad) {
				t.Errorf("result holds %q: %s", bad, s)
			}
		}
	}
}

func TestParseAppHostRefusals(t *testing.T) {
	wrap := func(inner string) string { return "<configuration>" + inner + "</configuration>" }
	deep := strings.Repeat("<a>", configparse.MaxDepth) + strings.Repeat("</a>", configparse.MaxDepth)
	big := wrap("<!-- " + strings.Repeat("x", configparse.MaxBytes) + " -->")
	cases := []struct {
		name string
		in   string
		want error
	}{
		{"doctype", `<!DOCTYPE configuration [<!ENTITY xxe SYSTEM "file:///C:/secret.txt">]>` + wrap("&xxe;"), configparse.ErrDTD},
		{"internal entity", `<!DOCTYPE c [<!ENTITY a "SENTINEL-7f3a">]><c>&a;</c>`, configparse.ErrDTD},
		{"too deep", wrap(deep), configparse.ErrDepth},
		{"too large", big, configparse.ErrTooLarge},
		{"empty", "", configparse.ErrSyntax},
		{"not xml", "just text", configparse.ErrSyntax},
		{"truncated", "<configuration><system.applicationHost>", configparse.ErrSyntax},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ah, err := configparse.ParseAppHost(strings.NewReader(c.in))
			if !errors.Is(err, c.want) || ah != nil {
				t.Fatalf("got (%v, %v), want error %v", ah, err, c.want)
			}
			if strings.Contains(err.Error(), "SENTINEL") || strings.Contains(err.Error(), "secret") {
				t.Errorf("error text carries input: %v", err)
			}
		})
	}
	// Just inside the depth limit passes.
	ok := strings.Repeat("<a>", configparse.MaxDepth-1) + strings.Repeat("</a>", configparse.MaxDepth-1)
	if _, err := configparse.ParseAppHost(strings.NewReader(ok)); err != nil {
		t.Errorf("depth %d refused: %v", configparse.MaxDepth-1, err)
	}
}

func TestParseAppHostBOMAndEncodingDecl(t *testing.T) {
	in := "\xEF\xBB\xBF" + `<?xml version="1.0" encoding="UTF-8"?><configuration><system.applicationHost><sites>` +
		`<site name="s" id="7"><logFile directory="D:\Logs\Café-日本" /></site></sites></system.applicationHost></configuration>`
	ah, err := configparse.ParseAppHost(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(ah.Sites) != 1 || ah.Sites[0].LogDir != `D:\Logs\Café-日本` {
		t.Errorf("sites = %+v", ah.Sites)
	}
}

func TestParseAppHostOverlongValue(t *testing.T) {
	in := `<configuration><system.applicationHost><sites><site id="1"><logFile directory="` +
		strings.Repeat("a", 5000) + `" /></site></sites></system.applicationHost></configuration>`
	ah, err := configparse.ParseAppHost(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if ah.Sites[0].LogDir != configparse.Overlong {
		t.Errorf("an overlong value was kept: %d bytes", len(ah.Sites[0].LogDir))
	}
}

const webConfigXML = `<?xml version="1.0" encoding="utf-8"?>
<configuration>
  <location path="." inheritInChildApplications="false">
    <system.webServer>
      <handlers><add name="aspNetCore" path="*" verb="*" modules="AspNetCoreModuleV2" /></handlers>
      <aspNetCore processPath="dotnet" arguments=".\web-a.dll --password SENTINEL-7f3a" stdoutLogEnabled="true" stdoutLogFile=".\logs\stdout" hostingModel="inprocess">
        <environmentVariables>
          <environmentVariable name="ConnectionStrings__Db" value="Server=203.0.113.5;Password=SENTINEL-7f3a" />
        </environmentVariables>
      </aspNetCore>
    </system.webServer>
  </location>
</configuration>`

func TestParseWebConfig(t *testing.T) {
	out, err := configparse.ParseWebConfig(strings.NewReader(webConfigXML))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || !out[0].Enabled || out[0].File != `.\logs\stdout` {
		t.Fatalf("stdout = %+v", out)
	}
	if s := fmt.Sprintf("%+v", out); strings.Contains(s, "SENTINEL") || strings.Contains(s, "203.0.113") {
		t.Errorf("result holds a secret: %s", s)
	}
}

func TestParseWebConfigVariants(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int
		on   bool
	}{
		{"direct, disabled", `<configuration><system.webServer><aspNetCore stdoutLogEnabled="false" stdoutLogFile="D:\Logs\App\out" /></system.webServer></configuration>`, 1, false},
		{"no stdout file", `<configuration><system.webServer><aspNetCore processPath="dotnet" /></system.webServer></configuration>`, 0, false},
		{"upper-case true", `<configuration><system.webServer><aspNetCore stdoutLogEnabled="True" stdoutLogFile="out" /></system.webServer></configuration>`, 1, true},
		{"wrong parent", `<configuration><system.web><aspNetCore stdoutLogFile="out" /></system.web></configuration>`, 0, false},
		{"no aspNetCore", `<configuration><appSettings><add key="k" value="SENTINEL-7f3a" /></appSettings></configuration>`, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := configparse.ParseWebConfig(strings.NewReader(c.in))
			if err != nil {
				t.Fatal(err)
			}
			if len(out) != c.want || (c.want > 0 && out[0].Enabled != c.on) {
				t.Errorf("got %+v", out)
			}
		})
	}
	if _, err := configparse.ParseWebConfig(strings.NewReader(`<!DOCTYPE a [<!ENTITY b "c">]><configuration/>`)); !errors.Is(err, configparse.ErrDTD) {
		t.Errorf("web.config DOCTYPE: %v", err)
	}
}

func FuzzParseAppHost(f *testing.F) {
	f.Add([]byte(appHostXML))
	f.Add([]byte(webConfigXML))
	f.Add([]byte(`<!DOCTYPE a [<!ENTITY b "c">]><a>&b;</a>`))
	f.Add([]byte("\xEF\xBB\xBF<configuration/>"))
	f.Add([]byte(`<configuration><system.applicationHost><sites><site id="1"><logFile directory="x"/></site></sites></system.applicationHost></configuration>`))
	f.Fuzz(func(t *testing.T, in []byte) {
		ah, err := configparse.ParseAppHost(strings.NewReader(string(in)))
		if err != nil {
			if ah != nil {
				t.Fatal("result and error together")
			}
			return
		}
		if len(ah.Sites) > 2048 || len(ah.Pools) > 1024 {
			t.Fatal("cap exceeded")
		}
		for _, s := range ah.Sites {
			for _, c := range s.ID {
				if c < '0' || c > '9' {
					t.Fatalf("site id %q is not digits", s.ID)
				}
			}
		}
		if out, err := configparse.ParseWebConfig(strings.NewReader(string(in))); err == nil && len(out) > 8 {
			t.Fatal("stdout cap exceeded")
		}
	})
}

// utf16Of encodes s as UTF-16 with a byte order mark.
func utf16Of(s string, le bool) []byte {
	out := []byte{0xFF, 0xFE}
	if !le {
		out = []byte{0xFE, 0xFF}
	}
	for _, u := range utf16.Encode([]rune(s)) {
		if le {
			out = append(out, byte(u), byte(u>>8))
		} else {
			out = append(out, byte(u>>8), byte(u))
		}
	}
	return out
}

const appHostSmall = `<?xml version="1.0" encoding="utf-16"?><configuration><system.applicationHost><sites>` +
	`<site name="SENTINEL-7f3a" id="7"><logFile directory="D:\Logs\Café-日本" /></site></sites></system.applicationHost></configuration>`

func TestParseAppHostUTF16(t *testing.T) {
	for name, in := range map[string][]byte{
		"utf-16le": utf16Of(appHostSmall, true),
		"utf-16be": utf16Of(appHostSmall, false),
	} {
		t.Run(name, func(t *testing.T) {
			ah, err := configparse.ParseAppHost(bytes.NewReader(in))
			if err != nil {
				t.Fatal(err)
			}
			if len(ah.Sites) != 1 || ah.Sites[0].ID != "7" || ah.Sites[0].LogDir != `D:\Logs\Café-日本` {
				t.Errorf("sites = %+v", ah.Sites)
			}
		})
	}
	// web.config goes through the same reader.
	wc := utf16Of(`<?xml version="1.0" encoding="utf-16"?><configuration><system.webServer><aspNetCore processPath="dotnet" stdoutLogEnabled="true" stdoutLogFile=".\logs\stdout"/></system.webServer></configuration>`, true)
	if _, err := configparse.ParseWebConfig(bytes.NewReader(wc)); err != nil {
		t.Errorf("UTF-16 web.config: %v", err)
	}
}

func TestParseAppHostDeclaredLatin1(t *testing.T) {
	in := "<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><configuration><system.applicationHost><sites>" +
		"<site id=\"3\"><logFile directory=\"D:\\Logs\\Caf\xe9\" /></site></sites></system.applicationHost></configuration>"
	ah, err := configparse.ParseAppHost(strings.NewReader(in))
	if err != nil || len(ah.Sites) != 1 || ah.Sites[0].LogDir != "D:\\Logs\\Café" {
		t.Fatalf("%+v %v", ah, err)
	}
	if _, err := configparse.ParseAppHost(strings.NewReader(`<?xml version="1.0" encoding="x-unknown"?><configuration/>`)); !errors.Is(err, configparse.ErrSyntax) {
		t.Errorf("unknown encoding: %v", err)
	}
}

func TestParseAppHostUTF16KeepsTheLimits(t *testing.T) {
	// A DOCTYPE is refused whatever the encoding.
	dtd := utf16Of(`<!DOCTYPE configuration [<!ENTITY xxe "SENTINEL-7f3a">]><configuration>&xxe;</configuration>`, true)
	if _, err := configparse.ParseAppHost(bytes.NewReader(dtd)); !errors.Is(err, configparse.ErrDTD) {
		t.Errorf("UTF-16 DOCTYPE: %v", err)
	}
	// Depth.
	deep := utf16Of(strings.Repeat("<a>", configparse.MaxDepth+2)+strings.Repeat("</a>", configparse.MaxDepth+2), true)
	if _, err := configparse.ParseAppHost(bytes.NewReader(deep)); !errors.Is(err, configparse.ErrDepth) {
		t.Errorf("UTF-16 depth: %v", err)
	}
	// Size, measured on the bytes as they come.
	big := utf16Of("<configuration><!-- "+strings.Repeat("x", configparse.MaxBytes/2)+" --></configuration>", true)
	if _, err := configparse.ParseAppHost(bytes.NewReader(big)); !errors.Is(err, configparse.ErrTooLarge) {
		t.Errorf("UTF-16 size: %v", err)
	}
}

// siteDoc wraps the sites element of an applicationHost.config.
func siteDoc(sites string) string {
	return `<configuration><system.applicationHost><sites>` + sites + `</sites></system.applicationHost></configuration>`
}

func parseSites(t *testing.T, sites string) []configparse.Site {
	t.Helper()
	ah, err := configparse.ParseAppHost(strings.NewReader(siteDoc(sites)))
	if err != nil {
		t.Fatal(err)
	}
	return ah.Sites
}

func TestParseAppHostSiteNames(t *testing.T) {
	long := strings.Repeat("Ж", 40) // 80 bytes, two per character
	cases := []struct{ name, attr, want string }{
		{"plain", `name="Shop"`, "Shop"},
		{"spaces inside kept, outside trimmed", `name="  Orders API  "`, "Orders API"},
		{"no name attribute", ``, ""},
		{"empty name", `name=""`, ""},
		{"only white space", `name="   "`, ""},
		{"control character becomes a question mark", `name="a&#9;b"`, "a?b"},
		{"non-breaking space is not printable", "name=\"a b\"", "a?b"},
		{"cut at 64 bytes on a character boundary", `name="` + long + `"`, strings.Repeat("Ж", 32)},
		{"ascii cut at 64 bytes", `name="` + strings.Repeat("x", 200) + `"`, strings.Repeat("x", 64)},
		{"markup and a marker are only text", `name="&lt;b&gt;SENTINEL-7f3a"`, "<b>SENTINEL-7f3a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseSites(t, `<site `+tc.attr+` id="7"></site>`)
			if len(got) != 1 || got[0].Name != tc.want {
				t.Fatalf("name = %+v, want %q", got, tc.want)
			}
			if len(got[0].Name) > 64 {
				t.Errorf("name has %d bytes", len(got[0].Name))
			}
		})
	}
}

func TestParseAppHostSitePools(t *testing.T) {
	app := func(pool string) string {
		if pool == "-" {
			return `<application path="/"><virtualDirectory path="/" physicalPath="D:/Sites/a" /></application>`
		}
		return `<application path="` + pool + `" applicationPool="` + pool + `"><virtualDirectory path="/" physicalPath="D:/Sites/a" /></application>`
	}
	cases := []struct{ name, body, want string }{
		{"one application", app("pool-a"), "[pool-a]"},
		{"two applications, two pools, in order", app("pool-b") + app("pool-a"), "[pool-b pool-a]"},
		{"one pool twice is kept once", app("pool-a") + app("pool-a"), "[pool-a]"},
		{"default after the applications fills the gap", app("-") + `<applicationDefaults applicationPool="DefaultAppPool" />`, "[DefaultAppPool]"},
		{"default before the applications fills the gap", `<applicationDefaults applicationPool="DefaultAppPool" />` + app("-"), "[DefaultAppPool]"},
		{"default is not added when every application names its pool", app("pool-a") + `<applicationDefaults applicationPool="DefaultAppPool" />`, "[pool-a]"},
		{"default and own pool together", app("pool-a") + app("-") + `<applicationDefaults applicationPool="DefaultAppPool" />`, "[pool-a DefaultAppPool]"},
		{"no default, no pool", app("-"), "[]"},
		{"no application, a default", `<applicationDefaults applicationPool="DefaultAppPool" />`, "[]"},
		{"a pool name with a control character is left out", `<application path="/" applicationPool="bad&#9;name"></application>`, "[]"},
		{"an overlong pool name is left out", `<application path="/" applicationPool="` + strings.Repeat("p", 129) + `"></application>`, "[]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseSites(t, `<site name="s" id="1">`+tc.body+`</site>`)
			if len(got) != 1 || fmt.Sprint(got[0].Pools) != tc.want {
				t.Fatalf("pools = %+v, want %s", got, tc.want)
			}
		})
	}
	t.Run("capped per site", func(t *testing.T) {
		var b strings.Builder
		for i := 0; i < 40; i++ {
			b.WriteString(app(fmt.Sprintf("pool-%02d", i)))
		}
		got := parseSites(t, `<site id="1">`+b.String()+`</site>`)
		if len(got[0].Pools) != 16 || got[0].Pools[0] != "pool-00" || got[0].Pools[15] != "pool-15" {
			t.Fatalf("pools = %v", got[0].Pools)
		}
	})
	t.Run("a dropped site keeps nothing and does not leak into the next one", func(t *testing.T) {
		got := parseSites(t, `<site name="bad" id="x">`+app("pool-x")+`</site><site name="ok" id="2">`+app("pool-y")+`</site>`)
		if len(got) != 1 || got[0].Name != "ok" || fmt.Sprint(got[0].Pools) != "[pool-y]" {
			t.Fatalf("sites = %+v", got)
		}
	})
	t.Run("a dropped site after a kept one adds nothing to the kept one", func(t *testing.T) {
		got := parseSites(t, `<site name="ok" id="1">`+app("pool-a")+`</site><site name="bad" id="x">`+app("pool-x")+`</site>`)
		if len(got) != 1 || fmt.Sprint(got[0].Pools) != "[pool-a]" {
			t.Fatalf("sites = %+v", got)
		}
	})
	t.Run("a default of one site is not used by the next", func(t *testing.T) {
		got := parseSites(t, `<site id="1">`+app("-")+`<applicationDefaults applicationPool="A" /></site><site id="2">`+app("-")+`</site>`)
		if fmt.Sprint(got[0].Pools) != "[A]" || fmt.Sprint(got[1].Pools) != "[]" {
			t.Fatalf("sites = %+v", got)
		}
	})
}
