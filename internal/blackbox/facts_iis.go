package blackbox

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
)

// BL-798: what IIS is configured to serve and how its pools run, as fingerprints. A user name or password in
// applicationHost.config is never read into the fingerprint, and no name or binding is kept.

// iisConfigFacts fingerprints the bindings and pool settings of an applicationHost.config. The bindings count is of
// bindings, the pools count of pools. A document that is not whole gives an error, never a half fingerprint.
func iisConfigFacts(data []byte) (bindings, pools *SetFact, err error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var stack []string // element names, with the name attribute of a named one
	var bindingSet, poolSet []string
	nBindings, nPools, seen := 0, 0, false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		switch el := tok.(type) {
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.StartElement:
			label := el.Name.Local
			if n := xmlAttr(el, "name"); n != "" {
				label += "[" + n + "]"
			} else if p := xmlAttr(el, "path"); p != "" {
				label += "[" + p + "]"
			}
			stack = append(stack, label)
			path := strings.Join(stack, "/")
			switch {
			case slices.Contains(stack, "applicationPools"):
				seen = true
				if el.Name.Local == "add" && len(stack) > 1 && stack[len(stack)-2] == "applicationPools" {
					nPools++
				}
				poolSet = append(poolSet, path)
				for _, a := range el.Attr {
					switch strings.ToLower(a.Name.Local) {
					case "username", "password", "value": // value: environment variables, which can hold secrets
					default:
						poolSet = append(poolSet, path+"@"+a.Name.Local+"="+a.Value)
					}
				}
			case slices.Contains(stack, "sites"):
				seen = true
				switch el.Name.Local {
				case "binding":
					nBindings++
					bindingSet = append(bindingSet, strings.Join(stack[:len(stack)-1], "/")+"|"+xmlAttr(el, "protocol")+"|"+xmlAttr(el, "bindingInformation")+"|"+xmlAttr(el, "sslFlags"))
				case "virtualDirectory":
					bindingSet = append(bindingSet, path+"|"+xmlAttr(el, "physicalPath"))
				case "application":
					bindingSet = append(bindingSet, path+"|"+xmlAttr(el, "applicationPool"))
				}
			}
		}
	}
	if !seen {
		return nil, nil, errors.New("blackbox: no sites or application pools in the document")
	}
	bindings, pools = setFact(bindingSet), setFact(poolSet)
	bindings.Count, pools.Count = nBindings, nPools
	return bindings, pools, nil
}

func xmlAttr(el xml.StartElement, name string) string {
	for _, a := range el.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
