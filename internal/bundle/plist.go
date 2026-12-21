package bundle

import (
	"bytes"
	"cmp"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"slices"
)

// entry is a key of a dictionary in a property list. Its value is a string,
// a bool, an int, which is written as a real number as codesign does, []byte
// or []entry.
type entry struct {
	key   string
	value any
}

// plist returns the XML property list holding a dictionary, laid out as the
// system does it, with the keys in order.
func plist(dict []entry) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
`)
	writeDict(&b, dict, "")
	b.WriteString("</plist>\n")
	return b.Bytes()
}

func writeDict(b *bytes.Buffer, dict []entry, indent string) {
	slices.SortFunc(dict, func(a, b entry) int { return cmp.Compare(a.key, b.key) })
	fmt.Fprintf(b, "%s<dict>\n", indent)
	in := indent + "\t"
	for _, e := range dict {
		fmt.Fprintf(b, "%s<key>%s</key>\n", in, escape(e.key))
		switch v := e.value.(type) {
		case string:
			fmt.Fprintf(b, "%s<string>%s</string>\n", in, escape(v))
		case bool:
			fmt.Fprintf(b, "%s<%t/>\n", in, v)
		case int:
			fmt.Fprintf(b, "%s<real>%d</real>\n", in, v)
		case []byte:
			fmt.Fprintf(b, "%[1]s<data>\n%[1]s%[2]s\n%[1]s</data>\n", in, base64.StdEncoding.EncodeToString(v))
		case []entry:
			writeDict(b, v, in)
		default:
			panic(fmt.Sprintf("bundle: %T in a property list", v))
		}
	}
	fmt.Fprintf(b, "%s</dict>\n", indent)
}

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s)) // a buffer takes everything
	return b.String()
}

// codeResources returns the list of the bundle's other files that the
// signature covers. The rules say which files belong to it, for whoever
// checks the signature, and are the ones codesign writes.
func codeResources(files map[string][]byte) []byte {
	var old, now []entry
	for name, data := range files {
		h1, h2 := sha1.Sum(data), sha256.Sum256(data)
		old = append(old, entry{name, h1[:]})
		now = append(now, entry{name, []entry{{"hash2", h2[:]}}})
	}
	rule := func(weight int, flag string) []entry {
		e := []entry{{"weight", weight}}
		if flag != "" {
			e = append(e, entry{flag, true})
		}
		return e
	}
	languages := func() []entry {
		return []entry{
			{`^Resources/.*\.lproj/`, rule(1000, "optional")},
			{`^Resources/.*\.lproj/locversion.plist$`, rule(1100, "omit")},
			{`^Resources/Base\.lproj/`, rule(1010, "")},
		}
	}
	return plist([]entry{
		{"files", old},
		{"files2", now},
		{"rules", append(languages(),
			entry{`^Resources/`, true},
			entry{`^version.plist$`, true},
		)},
		{"rules2", append(languages(),
			entry{`.*\.dSYM($|/)`, rule(11, "")},
			entry{`^(.*/)?\.DS_Store$`, rule(2000, "omit")},
			entry{`^(Frameworks|SharedFrameworks|PlugIns|Plug-ins|XPCServices|Helpers|MacOS|Library/(Automator|Spotlight|LoginItems))/`, rule(10, "nested")},
			entry{`^.*`, true},
			entry{`^Info\.plist$`, rule(20, "omit")},
			entry{`^PkgInfo$`, rule(20, "omit")},
			entry{`^Resources/`, rule(20, "")},
			entry{`^[^/]+$`, rule(10, "nested")},
			entry{`^embedded\.provisionprofile$`, rule(20, "")},
			entry{`^version\.plist$`, rule(20, "")},
		)},
	})
}
