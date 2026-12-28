// Package message reads the messages an app sends, from the files where teams
// already keep them.
package message

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"encoding/base64"
	"html"
)

// Channel is how a message reaches the phone.
type Channel string

const (
	Push  Channel = "push"
	SMS   Channel = "sms"
	Email Channel = "email"
)

// Message is one template.
type Message struct {
	ID        string   `json:"id"`
	Channel   Channel  `json:"channel"`
	From      string   `json:"from,omitempty"` // app name, SMS sender or email sender
	Title     string   `json:"title,omitempty"`
	Subtitle  string   `json:"subtitle,omitempty"`
	Body      string   `json:"body,omitempty"`
	Subject   string   `json:"subject,omitempty"`
	Preheader string   `json:"preheader,omitempty"`
	Buttons   []string `json:"buttons,omitempty"`
	Lang      string   `json:"lang,omitempty"` // empty means English
	File      string   `json:"-"`
}

// English reports whether the built-in words apply.
func (m *Message) English() bool {
	return m.Lang == "" || strings.HasPrefix(strings.ToLower(m.Lang), "en")
}

// Allow accepts a finding on purpose.
type Allow struct {
	ID   string `json:"id"` // a message, or * for all of them
	Word string `json:"word"`
	Why  string `json:"why"`
}

// Set is everything read from the files.
type Set struct {
	App      string              `json:"app"`
	Files    []string            `json:"files"`
	Messages []*Message          `json:"messages"`
	Samples  map[string][]string `json:"samples"`
	Words    map[string][]string `json:"words"`
	Allow    []Allow             `json:"allow"`
}

// Load reads any number of files into one set. match picks which entries of a
// strings file are messages, since most of them are button labels and the like.
func Load(paths []string, match *regexp.Regexp) (*Set, error) {
	all := &Set{Samples: map[string][]string{}, Words: map[string][]string{}}
	seen := map[string]bool{}
	var add func(path string) error
	add = func(path string) error {
		if abs, err := filepath.Abs(path); err == nil {
			if seen[abs] {
				return nil
			}
			seen[abs] = true
		}
		s, err := read(path, match)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if s.App != "" {
			all.App = s.App
		}
		for k, v := range s.Samples {
			all.Samples[strings.ToLower(k)] = v
		}
		for k, v := range s.Words {
			all.Words[k] = append(all.Words[k], v...)
		}
		all.Allow = append(all.Allow, s.Allow...)
		for _, m := range s.Messages {
			m.File = path
			all.Messages = append(all.Messages, m)
		}
		for _, pattern := range s.Files {
			found, err := filepath.Glob(filepath.Join(filepath.Dir(path), pattern))
			if err != nil {
				return err
			}
			if len(found) == 0 {
				return fmt.Errorf("%s: nothing matches %q", path, pattern)
			}
			for _, f := range found {
				if err := add(f); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, p := range paths {
		if err := add(p); err != nil {
			return nil, err
		}
	}
	for _, a := range all.Allow {
		if a.ID == "" || a.Word == "" || strings.TrimSpace(a.Why) == "" {
			return nil, errors.New("every entry in allow needs an id, a word and a reason why")
		}
	}
	for _, m := range all.Messages {
		if m.From == "" && m.Channel == Push {
			m.From = all.App
		}
	}
	return all, nil
}

func read(path string, match *regexp.Regexp) (*Set, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		return fromJSON(raw)
	case ".xcstrings":
		return fromCatalog(raw, match)
	case ".strings":
		return &Set{Messages: group(appleStrings(string(raw)), folderLang(path), match)}, nil
	case ".xml":
		kv, err := androidStrings(raw)
		if err != nil {
			return nil, err
		}
		return &Set{Messages: group(kv, folderLang(path), match)}, nil
	case ".eml":
		m, err := fromEmail(raw)
		if err != nil {
			return nil, err
		}
		m.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		return &Set{Messages: []*Message{m}}, nil
	}
	return nil, errors.New("only .json, .eml, .strings, .xcstrings and Android .xml files can be read")
}

func fromJSON(raw []byte) (*Set, error) {
	s := &Set{}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields() // a misspelt field would go unchecked in silence
	if err := d.Decode(s); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for i, m := range s.Messages {
		if m.ID == "" {
			return nil, fmt.Errorf("message %d has no id", i+1)
		}
		if ids[m.ID+"/"+m.Lang] {
			return nil, fmt.Errorf("there are two messages called %s", m.ID)
		}
		ids[m.ID+"/"+m.Lang] = true
		switch m.Channel {
		case Push, SMS:
			if m.Subject != "" || m.Preheader != "" {
				return nil, fmt.Errorf("%s: only an email has a subject or a preheader", m.ID)
			}
		case Email:
			if m.Title != "" {
				return nil, fmt.Errorf("%s: an email has a subject, and no title", m.ID)
			}
		default:
			return nil, fmt.Errorf("%s: channel has to be push, sms or email", m.ID)
		}
	}
	return s, nil
}

// Strings files hold a title and a body as separate entries whose names differ
// only at the end.
var ending = regexp.MustCompile(`(?i)[._\- ]?(title|subtitle|body|text|message|content|subject|description)$`)

// DefaultMatch picks the entries that look like messages.
var DefaultMatch = regexp.MustCompile(`(?i)(notif|push|sms|remind|alert_?(title|body))`)

func group(kv [][2]string, lang string, match *regexp.Regexp) []*Message {
	by := map[string]*Message{}
	var out []*Message
	for _, e := range kv {
		key, value := e[0], e[1]
		if !match.MatchString(key) || strings.TrimSpace(value) == "" {
			continue
		}
		stem, part := key, "body"
		if m := ending.FindStringSubmatchIndex(key); m != nil && m[0] > 0 {
			stem, part = key[:m[0]], strings.ToLower(key[m[2]:m[3]])
		}
		m := by[stem]
		if m == nil {
			m = &Message{ID: stem, Channel: Push, Lang: lang}
			if strings.Contains(strings.ToLower(key), "sms") {
				m.Channel = SMS
			}
			by[stem] = m
			out = append(out, m)
		}
		switch part {
		case "title", "subject":
			m.Title = value
		case "subtitle":
			m.Subtitle = value
		default:
			if m.Body != "" {
				value = m.Body + " " + value
			}
			m.Body = value
		}
	}
	return out
}

var langFolder = regexp.MustCompile(`^(?:values-([a-z]{2,3})(?:-r?[A-Za-z0-9]+)*|([a-z]{2,3})(?:-[A-Za-z0-9]+)*\.lproj)$`)

// folderLang works out the language from values-fr or fr.lproj.
func folderLang(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if m := langFolder.FindStringSubmatch(filepath.Base(filepath.Dir(abs))); m != nil {
		return m[1] + m[2]
	}
	return ""
}

var appleEntry = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|"((?:[^"\\]|\\.)*)"\s*=\s*"((?:[^"\\]|\\.)*)"\s*;`)

func appleStrings(s string) [][2]string {
	var out [][2]string
	for _, m := range appleEntry.FindAllStringSubmatch(s, -1) {
		if m[1] != "" {
			out = append(out, [2]string{unescape(m[1]), unescape(m[2])})
		}
	}
	return out
}

func unescape(s string) string {
	return strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\"`, `"`, `\'`, `'`, `\\`, `\`, `\@`, "@", `\?`, "?").Replace(s)
}

func androidStrings(raw []byte) ([][2]string, error) {
	var out [][2]string
	d := xml.NewDecoder(strings.NewReader(string(raw)))
	name, depth := "", 0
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
			} else if t.Name.Local == "string" {
				depth = 1
				text.Reset()
				for _, a := range t.Attr {
					if a.Name.Local == "name" {
						name = a.Value
					}
				}
			}
		case xml.CharData:
			if depth > 0 {
				text.Write(t)
			}
		case xml.EndElement:
			if depth > 0 {
				if depth--; depth == 0 {
					out = append(out, [2]string{name, unescape(strings.Trim(strings.TrimSpace(text.String()), `"`))})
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
	langs := map[string][][2]string{}
	for key, s := range c.Strings {
		if _, ok := s.Localizations[c.SourceLanguage]; !ok {
			langs[c.SourceLanguage] = append(langs[c.SourceLanguage], [2]string{key, key})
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
				langs[lang] = append(langs[lang], [2]string{key, v})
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
		kv := langs[l]
		sort.SliceStable(kv, func(i, j int) bool { return kv[i][0] < kv[j][0] })
		s.Messages = append(s.Messages, group(kv, l, match)...)
	}
	return s, nil
}

func fromEmail(raw []byte) (*Message, error) {
	e, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	words := new(mime.WordDecoder)
	head := func(k string) string {
		v := e.Header.Get(k)
		if d, err := words.DecodeHeader(v); err == nil {
			return d
		}
		return v
	}
	m := &Message{Channel: Email, From: head("From"), Subject: head("Subject")}
	if a, err := mail.ParseAddress(e.Header.Get("From")); err == nil {
		// The phone shows the name, and the address when there is no name.
		if m.From = a.Name; m.From == "" {
			m.From = a.Address
		}
	}
	plain, rich, err := parts(e.Body, e.Header.Get("Content-Type"), e.Header.Get("Content-Transfer-Encoding"))
	if err != nil {
		return nil, err
	}
	m.Preheader = strings.TrimSpace(plain)
	if strings.TrimSpace(rich) != "" {
		m.Preheader = Strip(rich)
	}
	return m, nil
}

func parts(r io.Reader, kind, encoding string) (plain, rich string, err error) {
	media, params, err := mime.ParseMediaType(kind)
	if err != nil {
		media = "text/plain"
	}
	if strings.HasPrefix(media, "multipart/") {
		mr := multipart.NewReader(r, params["boundary"])
		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				return plain, rich, nil
			}
			if err != nil {
				return "", "", err
			}
			a, b, err := parts(p, p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"))
			if err != nil {
				return "", "", err
			}
			plain, rich = plain+a, rich+b
		}
	}
	switch strings.ToLower(encoding) {
	case "quoted-printable":
		r = quotedprintable.NewReader(r)
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, r)
	}
	b, err := io.ReadAll(r)
	switch media {
	case "text/html":
		return "", string(b), err
	case "text/plain":
		return string(b), "", err
	}
	return "", "", err
}

var (
	unseen = regexp.MustCompile(`(?is)<!--.*?-->|<head\b.*?</head>|<(style|script|title)\b.*?</(style|script|title)>`)
	tag    = regexp.MustCompile(`(?s)<[^>]*>`)
)

// Strip leaves the text a mail app would use as the preview. Text hidden with
// CSS stays, because previews show it: that is how preheaders work.
func Strip(s string) string {
	s = tag.ReplaceAllString(unseen.ReplaceAllString(s, " "), " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}
