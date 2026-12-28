package message

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// entry is one line of a strings file.
type entry struct {
	key, value string
	line       int
}

// Strings files hold a title and a body as separate entries whose names differ
// only at the end.
var ending = regexp.MustCompile(`(?i)[._\- ]?(title|heading|subtitle|body|text|message|content|subject|preheader|preview|description)$`)

var pluralEnding = regexp.MustCompile(`[._](zero|one|two|few|many|other|plural)$`)

// DefaultMatch picks the entries that look like messages.
var DefaultMatch = regexp.MustCompile(`(?i)(notif|push|sms|remind|alert[._]?(title|body)|mailer|e?mails?[._].*(subject|preheader|preview))`)

var emailKey = regexp.MustCompile(`(?i)(mailer|(^|[._])e?mails?([._]|$))`)

func group(entries []entry, lang string, match *regexp.Regexp) []*Message {
	by := map[string]*Message{}
	var out []*Message
	parts := map[*Message]map[string][]string{}
	for _, e := range entries {
		if !match.MatchString(e.key) || strings.TrimSpace(e.value) == "" {
			continue
		}
		stem, part := pluralEnding.ReplaceAllString(e.key, ""), "body"
		if m := ending.FindStringSubmatchIndex(stem); m != nil && m[0] > 0 {
			stem, part = stem[:m[0]], strings.ToLower(stem[m[2]:m[3]])
		}
		m := by[stem]
		if m == nil {
			m = &Message{ID: stem, Channel: Push, Lang: lang, lines: map[string]int{"": e.line}}
			switch {
			case strings.Contains(strings.ToLower(e.key), "sms"):
				m.Channel = SMS
			case emailKey.MatchString(e.key):
				m.Channel = Email
			}
			by[stem] = m
			parts[m] = map[string][]string{}
			out = append(out, m)
		}
		switch part {
		case "title", "heading", "subject":
			part = "title"
			if m.Channel == Email {
				part = "subject"
			}
		case "subtitle":
		case "preheader", "preview":
			if part = "body"; m.Channel == Email {
				part = "preheader"
			}
		default:
			part = "body"
		}
		if m.lines[part] == 0 {
			m.lines[part] = e.line
		}
		parts[m][part] = append(parts[m][part], e.value)
	}
	for _, m := range out {
		p := parts[m]
		m.Title, m.Subtitle, m.Body = either(p["title"]), either(p["subtitle"]), either(p["body"])
		m.Subject, m.Preheader = either(p["subject"]), either(p["preheader"])
	}
	return out
}

// either holds several wordings of the same thing, such as one visit and many,
// as the branches of a plural. Each is then looked at by itself.
func either(values []string) string {
	if len(values) < 2 {
		return strings.Join(values, "")
	}
	var b strings.Builder
	b.WriteString("{n, plural,")
	for i, v := range values {
		fmt.Fprintf(&b, " =%d {%s}", i, v)
	}
	return b.String() + "}"
}

func lineAt(raw []byte, offset int) int {
	return 1 + bytes.Count(raw[:min(max(offset, 0), len(raw))], []byte("\n"))
}

// Languages found in the names of files, folders and top level keys.
var codes = func() map[string]bool {
	out := map[string]bool{}
	for _, c := range strings.Fields("af am ar az be bg bn bs ca cs cy da de el en es et eu fa fi fil fr ga gl gu he hi hr ht hu hy id is it ja ka kk km kn ko ky lo lt lv mk ml mn mr ms my nb ne nl nn no pa pl ps pt ro ru si sk sl so sq sr sv sw ta te th tl tr uk ur uz vi zh zu") {
		out[c] = true
	}
	return out
}()

var langCode = regexp.MustCompile(`^([a-zA-Z]{2,3})(?:[-_](?:r?[A-Za-z]{2}|[A-Za-z]{4}|\d{3})){0,2}$`)

func langOf(s string) string {
	if m := langCode.FindStringSubmatch(s); m != nil && codes[strings.ToLower(m[1])] {
		return strings.ToLower(m[1])
	}
	return ""
}

var fileEnding = regexp.MustCompile(`[._]([a-z]{2,3}(?:[-_](?:[A-Za-z]{2,4}|\d{3}))?)$`)

// pathLang works out the language from fr.lproj, values-fr, locales/fr/app.json,
// fr.json, app_fr.arb or messages.fr.yml.
func pathLang(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	base := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	if l := langOf(base); l != "" {
		return l
	}
	if m := fileEnding.FindStringSubmatch(base); m != nil {
		if l := langOf(m[1]); l != "" {
			return l
		}
	}
	dir := filepath.Base(filepath.Dir(abs))
	if strings.HasPrefix(dir, "LC_") {
		dir = filepath.Base(filepath.Dir(filepath.Dir(abs)))
	}
	dir = strings.TrimSuffix(strings.TrimPrefix(dir, "values-"), ".lproj")
	return langOf(dir)
}

// byLang splits entries whose first name is a language, the way Rails keeps
// them: en.user_mailer.welcome.subject.
func byLang(entries []entry, lang string, match *regexp.Regexp) *Set {
	roots := map[string][]entry{}
	var order []string
	for _, e := range entries {
		root, rest, _ := strings.Cut(e.key, ".")
		l := langOf(root)
		if l == "" || rest == "" {
			return &Set{Messages: group(entries, lang, match)}
		}
		if roots[l] == nil {
			order = append(order, l)
		}
		e.key = rest
		roots[l] = append(roots[l], e)
	}
	s := &Set{}
	for _, l := range order {
		s.Messages = append(s.Messages, group(roots[l], l, match)...)
	}
	return s
}

// flatJSON turns nested objects into dotted names, keeping their order.
func flatJSON(raw []byte) ([]entry, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var out []entry
	var walk func(name string) error
	join := func(a, b string) string {
		if a == "" {
			return b
		}
		return a + "." + b
	}
	walk = func(name string) error {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case string:
			out = append(out, entry{name, t, lineAt(raw, int(d.InputOffset()))})
		case json.Delim:
			for i := 0; d.More(); i++ {
				key := strconv.Itoa(i)
				if t == '{' {
					k, err := d.Token()
					if err != nil {
						return err
					}
					key = k.(string)
				}
				if err := walk(join(name, key)); err != nil {
					return err
				}
			}
			_, err := d.Token()
			return err
		}
		return nil
	}
	if err := walk(""); err != nil {
		return nil, err
	}
	return out, nil
}

// fromARB reads Flutter's files. Names that begin with @ are notes.
func fromARB(raw []byte, lang string, match *regexp.Regexp) (*Set, error) {
	all, err := flatJSON(raw)
	if err != nil {
		return nil, err
	}
	var kept []entry
	for _, e := range all {
		if e.key == "@@locale" {
			lang = langOf(e.value)
		}
		if !strings.HasPrefix(e.key, "@") {
			kept = append(kept, e)
		}
	}
	for i := range kept {
		// Flutter names are written visitReminderTitle.
		kept[i].key = camel.ReplaceAllString(kept[i].key, "${1}_$2")
	}
	return &Set{Messages: group(kept, lang, match)}, nil
}

var camel = regexp.MustCompile(`([a-z0-9])([A-Z])`)

var appleEntry = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|"((?:[^"\\]|\\.)*)"\s*=\s*"((?:[^"\\]|\\.)*)"\s*;`)

func appleStrings(raw []byte) []entry {
	var out []entry
	for _, m := range appleEntry.FindAllSubmatchIndex(raw, -1) {
		if m[2] >= 0 && m[3] > m[2] {
			out = append(out, entry{unescape(string(raw[m[2]:m[3]])), unescape(string(raw[m[4]:m[5]])), lineAt(raw, m[0])})
		}
	}
	return out
}

func unescape(s string) string {
	return strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\"`, `"`, `\'`, `'`, `\\`, `\`, `\@`, "@", `\?`, "?").Replace(s)
}

// androidStrings reads single strings, plurals and arrays.
func androidStrings(raw []byte) ([]entry, error) {
	var out []entry
	d := xml.NewDecoder(bytes.NewReader(raw))
	name, depth, line := "", 0, 0
	var text strings.Builder
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth > 0 {
				depth++ // markup inside a string, such as <b>
				continue
			}
			switch t.Name.Local {
			case "string", "plurals", "string-array":
				for _, a := range t.Attr {
					if a.Name.Local == "name" {
						name = a.Value
					}
				}
			case "item":
			default:
				continue
			}
			if t.Name.Local == "string" || t.Name.Local == "item" {
				depth, line = 1, lineAt(raw, int(d.InputOffset()))
				text.Reset()
			}
		case xml.CharData:
			if depth > 0 {
				text.Write(t)
			}
		case xml.EndElement:
			if depth > 0 {
				if depth--; depth == 0 {
					out = append(out, entry{name, unescape(strings.Trim(strings.TrimSpace(text.String()), `"`)), line})
				}
			}
		}
	}
}

func fromCatalog(raw []byte, match *regexp.Regexp) (*Set, error) {
	type unit struct {
		StringUnit struct{ Value string }
		Variations map[string]map[string]struct {
			StringUnit struct{ Value string }
		}
	}
	var c struct {
		SourceLanguage string
		Strings        map[string]struct{ Localizations map[string]unit }
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	langs := map[string][]entry{}
	add := func(lang, key, value string) {
		// The key as it is written, with the colon after it.
		quoted, _ := json.Marshal(key)
		line := 0
		if at := regexp.MustCompile(regexp.QuoteMeta(string(quoted)) + `\s*:`).FindIndex(raw); at != nil {
			line = lineAt(raw, at[0])
		}
		langs[lang] = append(langs[lang], entry{key, value, line})
	}
	for key, s := range c.Strings {
		if _, ok := s.Localizations[c.SourceLanguage]; !ok {
			add(c.SourceLanguage, key, key)
		}
		for lang, u := range s.Localizations {
			var values []string
			if u.StringUnit.Value != "" {
				values = append(values, u.StringUnit.Value)
			}
			for _, by := range u.Variations {
				for _, v := range by {
					values = append(values, v.StringUnit.Value)
				}
			}
			sort.Strings(values)
			for _, v := range values {
				add(lang, key, v)
			}
		}
	}
	var names []string
	for l := range langs {
		names = append(names, l)
	}
	sort.Strings(names)
	s := &Set{}
	for _, l := range names {
		es := langs[l]
		sort.SliceStable(es, func(i, j int) bool { return es[i].key < es[j].key })
		s.Messages = append(s.Messages, group(es, l, match)...)
	}
	return s, nil
}

// properties reads Java's format: name=value, with \ to carry a line on.
func properties(raw []byte) []entry {
	var out []entry
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		start, s := i, strings.TrimLeft(lines[i], " \t")
		if s == "" || s[0] == '#' || s[0] == '!' {
			continue
		}
		for trailing(s) && i+1 < len(lines) {
			i++
			s = s[:len(s)-1] + strings.TrimLeft(lines[i], " \t")
		}
		cut := -1
		for j := 0; j < len(s); j++ {
			if s[j] == '\\' {
				j++
			} else if strings.IndexByte("=: \t", s[j]) >= 0 {
				cut = j
				break
			}
		}
		if cut < 0 {
			continue
		}
		value := strings.TrimLeft(s[cut:], " \t")
		if value != "" && (value[0] == '=' || value[0] == ':') {
			value = strings.TrimLeft(value[1:], " \t")
		}
		// In MessageFormat a quote is doubled.
		out = append(out, entry{unicodeEscapes(s[:cut]), strings.ReplaceAll(unicodeEscapes(value), "''", "'"), start + 1})
	}
	return out
}

func trailing(s string) bool {
	n := len(s) - len(strings.TrimRight(s, `\`))
	return n%2 == 1
}

var unicodeEscape = regexp.MustCompile(`(?:\\u[0-9a-fA-F]{4})+|\\.`)

func unicodeEscapes(s string) string {
	return unicodeEscape.ReplaceAllStringFunc(s, func(e string) string {
		if strings.HasPrefix(e, `\u`) && len(e) >= 6 {
			var out string
			if json.Unmarshal([]byte(`"`+e+`"`), &out) == nil {
				return out
			}
		}
		switch e {
		case `\n`:
			return "\n"
		case `\t`:
			return "\t"
		}
		return e[1:]
	})
}

// gettext reads .po files. An entry is matched by its context and its source
// text, and by the files it is used in, since there is often no other name.
func gettext(raw []byte, lang string, match *regexp.Regexp) *Set {
	var out []entry
	var context, id, where string
	var values []string
	var into *string
	line := 0
	flush := func() {
		if id == "" && len(values) > 0 {
			for _, h := range strings.Split(values[0], "\n") {
				if v, ok := strings.CutPrefix(h, "Language:"); ok && langOf(strings.TrimSpace(v)) != "" {
					lang = langOf(strings.TrimSpace(v))
				}
			}
		} else if id != "" {
			key := id
			if context != "" {
				key = context
			}
			if !match.MatchString(key) && match.MatchString(where) {
				key = "notif: " + key // chosen for where it is used
			}
			said := false
			for _, v := range values {
				if v != "" {
					said = true
					out = append(out, entry{key, v, line})
				}
			}
			if !said {
				out = append(out, entry{key, id, line})
			}
		}
		context, id, where, values, into = "", "", "", nil, nil
	}
	for i, l := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		l = strings.TrimSpace(l)
		word, rest, _ := strings.Cut(l, " ")
		switch {
		case l == "":
			flush()
		case strings.HasPrefix(l, "#:"):
			if len(values) > 0 {
				flush()
			}
			where += l[2:]
		case strings.HasPrefix(l, "#"):
		case word == "msgctxt":
			if len(values) > 0 {
				flush()
			}
			into = &context
		case word == "msgid":
			if len(values) > 0 {
				flush()
			}
			into, line = &id, i+1
		case word == "msgid_plural":
			into = new(string)
		case strings.HasPrefix(word, "msgstr"):
			if len(values) == 0 {
				line = i + 1
			}
			values = append(values, "")
			into = &values[len(values)-1]
		}
		if strings.HasPrefix(l, `"`) {
			rest = l
		}
		if into != nil && strings.HasPrefix(rest, `"`) {
			if s, err := strconv.Unquote(rest); err == nil {
				*into += s
			}
		}
	}
	flush()
	return &Set{Messages: group(out, lang, match)}
}
