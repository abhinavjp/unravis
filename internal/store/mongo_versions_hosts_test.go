package store

import "testing"

// BL-AUD-061 review (low): the version memory keys a server by its host list. A seed list whose last host has no port made
// url.Parse fail, so such a server was never remembered. The host list is now cut by hand, and never keeps the user name, the
// password, the path or the options.
func TestHostsOfKeepsOnlyTheHostList(t *testing.T) {
	cases := map[string]string{
		"mongodb://a:27017,b":                           "a:27017,b",
		"mongodb://a,b:27018":                           "a,b:27018",
		"mongodb://u:p%40ss@a:1,b,c:3/db?replicaSet=rs": "a:1,b,c:3",
		"mongodb://user@host":                           "host",
		"MongoDB://Host:27017/":                         "Host:27017",
		"mongodb+srv://u:p@cluster.example.net/db":      "cluster.example.net",
		"mongodb://h?tls=true":                          "h",
		"mongodb://[::1]:27017,b":                       "[::1]:27017,b",
		"mongodb://admin:s3cr?et@db1:27017/x":           "db1:27017",
		"mongodb://admin:s3cr#et@db1,db2/x":             "db1,db2",
		"mongodb://a@b@db1":                             "",
		"http://a:1":                                    "",
		"":                                              "",
	}
	for in, want := range cases {
		if got := hostsOf(in); got != want {
			t.Errorf("hostsOf(%q) = %q; want %q", in, got, want)
		}
	}
}
