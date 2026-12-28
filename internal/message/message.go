// Package message reads the messages an app sends, from the files where teams
// already keep them.
package message

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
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

	lines map[string]int // where each part is in the file, and "" for the whole
}

// Language is the language without the country, and English if none was given.
func (m *Message) Language() string {
	l, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(m.Lang), "_", "-"), "-")
	if l == "" {
		return "en"
	}
	return l
}

// Line is where a part of the message is in its file, or 0 if that is not
// known. Parts are named as the report names them.
func (m *Message) Line(part string) int {
	switch part {
	case "app name", "sender name":
		part = "from"
	case "button":
		part = "buttons"
	case "preview text":
		if part = "preheader"; m.Preheader == "" {
			part = "body"
		}
	}
	if n := m.lines[part]; n > 0 {
		return n
	}
	return m.lines[""]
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

	// Skipped is the files in a folder that could not be read, and why.
	Skipped []string `json:"-"`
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
		if s.App != "" && all.App != "" && s.App != all.App {
			// Each file's messages come from its own app.
			for _, m := range s.Messages {
				if m.From == "" && m.Channel == Push {
					m.From = s.App
				}
			}
			s.App = all.App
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
			found, err := expand(filepath.Join(filepath.Dir(path), pattern))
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
		st, err := os.Stat(p)
		switch {
		case err == nil && st.IsDir():
			found, err := inFolder(p)
			if err != nil {
				return nil, err
			}
			for _, f := range found {
				if err := add(f); err != nil {
					// One odd file should not hide what is in the rest.
					all.Skipped = append(all.Skipped, err.Error())
				}
			}
		case err != nil && strings.ContainsAny(p, "*?["): // Windows leaves this to the program
			found, err := expand(p)
			if err != nil {
				return nil, err
			}
			if len(found) == 0 {
				return nil, fmt.Errorf("nothing matches %q", p)
			}
			for _, f := range found {
				if err := add(f); err != nil {
					return nil, err
				}
			}
		default:
			if err := add(p); err != nil {
				return nil, err
			}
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
	raw = bytes.TrimPrefix(raw, []byte("\ufeff"))
	lang := pathLang(path)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		if ours(raw, path) {
			return fromJSON(raw)
		}
		es, err := flatJSON(raw)
		if err != nil {
			return nil, err
		}
		return byLang(es, lang, match), nil
	case ".yml", ".yaml":
		es, err := flatYAML(raw)
		if err != nil {
			return nil, err
		}
		return byLang(es, lang, match), nil
	case ".arb":
		return fromARB(raw, lang, match)
	case ".po":
		return gettext(raw, lang, match), nil
	case ".properties":
		return &Set{Messages: group(properties(raw), lang, match)}, nil
	case ".xcstrings":
		return fromCatalog(raw, match)
	case ".strings":
		return &Set{Messages: group(appleStrings(utf16Text(raw)), lang, match)}, nil
	case ".xml":
		es, err := androidStrings(raw)
		if err != nil {
			return nil, err
		}
		return &Set{Messages: group(es, lang, match)}, nil
	case ".eml":
		m, err := fromEmail(raw)
		if err != nil {
			return nil, err
		}
		m.ID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		m.Lang = lang
		m.lines = map[string]int{"": 1}
		for _, part := range []string{"from", "subject"} {
			if at := regexp.MustCompile("(?im)^" + part + ":").FindIndex(raw); at != nil {
				m.lines[part] = lineAt(raw, at[0])
			}
		}
		return &Set{Messages: []*Message{m}}, nil
	}
	return nil, errors.New("only .json, .yml, .arb, .po, .properties, .strings, .xcstrings, Android .xml and .eml files can be read")
}

// Older .strings files are in UTF-16.
func utf16Text(raw []byte) []byte {
	if len(raw) < 2 || !(raw[0] == 0xFF && raw[1] == 0xFE || raw[0] == 0xFE && raw[1] == 0xFF) {
		return raw
	}
	var units []uint16
	for i := 2; i+1 < len(raw); i += 2 {
		if raw[0] == 0xFF {
			units = append(units, uint16(raw[i])|uint16(raw[i+1])<<8)
		} else {
			units = append(units, uint16(raw[i+1])|uint16(raw[i])<<8)
		}
	}
	return []byte(string(utf16.Decode(units)))
}

// ours tells facedown's own files from the many other uses of .json.
func ours(raw []byte, path string) bool {
	if filepath.Base(path) == "facedown.json" || bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		return true
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return false
	}
	for _, k := range []string{"messages", "files", "allow"} {
		if v := bytes.TrimSpace(top[k]); len(v) > 0 && v[0] == '[' {
			return true
		}
	}
	return false
}

func fromJSON(raw []byte) (*Set, error) {
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) { // only the messages
		raw = append(append([]byte(`{"messages":`), raw...), '}')
	}
	s := &Set{}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields() // a misspelt field would go unchecked in silence
	if err := d.Decode(s); err != nil {
		return nil, err
	}
	var where struct{ Messages []json.RawMessage }
	if err := json.Unmarshal(raw, &where); err != nil {
		return nil, err
	}
	from := 0
	for i, m := range where.Messages {
		at := from + max(0, bytes.Index(raw[from:], m))
		from = at + len(m)
		lines := map[string]int{"": lineAt(raw, at)}
		for _, part := range []string{"from", "title", "subtitle", "body", "subject", "preheader", "buttons"} {
			if k := bytes.Index(m, []byte(`"`+part+`"`)); k >= 0 {
				lines[part] = lineAt(raw, at+k)
			}
		}
		if s.Messages[i] == nil {
			return nil, fmt.Errorf("message %d is empty", i+1)
		}
		s.Messages[i].lines = lines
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
