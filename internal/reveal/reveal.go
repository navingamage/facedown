package reveal

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/navingamage/facedown/internal/message"
)

// How many characters a locked phone shows before it cuts a message off. Nobody
// publishes these and they shift with the phone and the text size, so they are
// round numbers near what people have measured.
const (
	TitleLimit   = 40
	IPhoneLimit  = 178
	AndroidLimit = 45
)

// Level says how bad a finding is.
type Level string

const (
	Tells Level = "tells" // gives something away
	Hints Level = "hints" // might, depending on who is looking
)

// Finding is one thing a stranger could learn.
type Finding struct {
	Where  string `json:"where"` // sender name, title, body and so on
	Word   string `json:"word"`
	Topic  string `json:"topic"`
	Learns string `json:"learns"`
	Level  Level  `json:"level"`
	Always bool   `json:"always"` // shown even when previews are turned off
	Note   string `json:"note,omitempty"`
	Line   int    `json:"line,omitempty"`

	// Nameless is set for a placeholder such as %@ that nobody has explained.
	Nameless bool `json:"nameless,omitempty"`
}

// Part is one piece of what the phone shows.
type Part struct {
	Where   string
	Text    string // with placeholders filled in
	Always  bool
	IPhone  int
	Android int
}

// Result is the judgement on one message.
type Result struct {
	ID       string          `json:"id"`
	Channel  message.Channel `json:"channel"`
	File     string          `json:"file,omitempty"`
	Line     int             `json:"line,omitempty"`
	Lang     string          `json:"lang,omitempty"`
	Findings []Finding       `json:"findings"`
	Instead  string          `json:"instead,omitempty"`
	Allowed  []string        `json:"allowed,omitempty"`
	Parts    []Part          `json:"-"`
}

// Worst returns the highest level found, or nothing.
func (r *Result) Worst() Level {
	worst := Level("")
	for _, f := range r.Findings {
		if f.Level == Tells {
			return Tells
		}
		worst = f.Level
	}
	return worst
}

// OnlyNameless reports whether the one thing to say about a message is that it
// has placeholders without names.
func (r *Result) OnlyNameless() bool {
	for _, f := range r.Findings {
		if !f.Nameless {
			return false
		}
	}
	return len(r.Findings) > 0
}

// Report is the judgement on a whole set.
type Report struct {
	Results []*Result `json:"messages"`
	Foreign int       `json:"other_languages"` // checked only for the user's own words
	Unused  []string  `json:"unused_allow,omitempty"`
	Known   int       `json:"known,omitempty"`      // left out because a baseline has them
	Settled int       `json:"settled,omitempty"`    // in the baseline and no longer found
	Skipped []string  `json:"unreadable,omitempty"` // files in a folder that could not be read
}

// Failed reports whether anything should stop a release.
func (r *Report) Failed(strict bool) bool {
	for _, x := range r.Results {
		if w := x.Worst(); w == Tells || strict && w == Hints {
			return true
		}
	}
	return false
}

// Check judges every message in a set.
func Check(s *message.Set) (*Report, error) {
	l, err := newLexicon(s.Words)
	if err != nil {
		return nil, err
	}
	if len(s.Messages) == 0 {
		return nil, fmt.Errorf("no messages were found")
	}
	rep := &Report{Skipped: s.Skipped}
	used := make([]bool, len(s.Allow))
	for _, m := range s.Messages {
		r := &Result{ID: m.ID, Channel: m.Channel, File: m.File, Line: m.Line(""), Lang: m.Lang, Findings: []Finding{}}
		if languages[m.Language()] == nil {
			rep.Foreign++
		}
		seen := map[string]bool{}
		for i := range variants(m, s.Samples) {
			parts := show(m, s.Samples, i)
			if i == 0 {
				r.Parts = parts
			}
			for _, p := range parts {
				for _, f := range l.judge(p, m.Language()) {
					r.add(f, seen)
				}
			}
		}
		for _, f := range unknowns(m, s.Samples) {
			r.add(f, seen)
		}
		for i := range r.Findings {
			r.Findings[i].Line = m.Line(r.Findings[i].Where)
		}
		r.allow(s.Allow, used)
		if len(r.Findings) > 0 && !r.OnlyNameless() {
			r.Instead = instead(m, r.Findings)
		}
		rep.Results = append(rep.Results, r)
	}
	for i, a := range s.Allow {
		if !used[i] {
			rep.Unused = append(rep.Unused, a.ID+": "+a.Word)
		}
	}
	return rep, nil
}

func (r *Result) add(f Finding, seen map[string]bool) {
	if k := f.Where + "\x00" + strings.ToLower(f.Word); !seen[k] {
		seen[k] = true
		r.Findings = append(r.Findings, f)
	}
}

func (r *Result) allow(list []message.Allow, used []bool) {
	kept := []Finding{}
	for _, f := range r.Findings {
		ok := false
		for i, a := range list {
			if (a.ID == "*" || a.ID == r.ID) && strings.EqualFold(a.Word, f.Word) {
				ok, used[i] = true, true
			}
		}
		if ok {
			r.Allowed = append(r.Allowed, f.Word)
		} else {
			kept = append(kept, f)
		}
	}
	r.Findings = kept
}

var (
	amount  = regexp.MustCompile(`(?i)(?:[$£€₹]\s?\d[\d,]*(?:\.\d+)?|\b\d[\d,]*(?:\.\d+)?\s?(?:dollars|pounds|euros|usd|gbp|eur|euro|reais|pesos)\b|\b\d[\d.,]*\s?(?:€|£|kr\b|zł))`)
	code    = regexp.MustCompile(`(?i)\b(?:code|passcode|pin|otp|tan|c[oó]digo|codice)\b[^\d\n]{0,20}(\d[\d \-]{2,8}\d)|(\d[\d \-]{2,8}\d)[^\d\n]{1,24}\b(?:code|passcode|pin|otp|tan|c[oó]digo|codice)\b`)
	abroad  = regexp.MustCompile(`\b(?:Calle|Avenida|Plaza|Paseo|Rua|Praça|Travessa|Via|Viale|Piazza|Corso)\s+(?:[\p{L}'’.]+\s+){0,4}\p{L}+,?\s+(?:n[.º°]*\s*)?\d{1,5}\b|\b\d{1,4}(?:\s?(?:bis|ter))?,?\s+(?:rue|avenue|boulevard|place|allée|impasse|quai)\s+[\p{L}'’]+(?:\s+\p{Lu}[\p{L}'’\-]+)*|\p{Lu}[\p{L}\-]*(?:straße|strasse|str\.|weg|platz|allee|gasse)\s+\d{1,4}\b`)
	address = regexp.MustCompile(`\b\d{1,5}\s+(?:[A-Z][\w']+\s+){1,3}(?:Street|St|Road|Rd|Avenue|Ave|Lane|Ln|Drive|Dr|Boulevard|Blvd|Court|Ct|Place|Pl|Way|Close|Square)\b`)
)

func (l *lexicon) judge(p Part, lang string) []Finding {
	var out []Finding
	add := func(word string, start int, topic, learns string, level Level, note string) {
		f := Finding{Where: p.Where, Word: word, Topic: topic, Learns: learns, Level: level, Always: p.Always, Note: note}
		if start >= max(p.IPhone, p.Android) {
			f.Level = Hints
			f.Note = "usually cut off, and shown when the notification is pulled open"
		} else if start >= min(p.IPhone, p.Android) && note == "" {
			f.Note = "iPhone shows this much, and Android does when it is pulled open"
		}
		out = append(out, f)
	}
	at := func(i int) int { return len([]rune(p.Text[:i])) }
	for _, m := range l.find(p.Text, lang, p.Always) {
		level, note := Hints, ""
		if m.tells {
			level = Tells
		}
		if m.link {
			note = "the web address says it"
		}
		add(m.text, m.start, m.topic.Key, m.topic.Learns, level, note)
	}
	for _, m := range amount.FindAllStringIndex(p.Text, -1) {
		add(p.Text[m[0]:m[1]], at(m[0]), "money", "how much money is involved", Hints, "")
	}
	for _, m := range code.FindAllStringSubmatchIndex(p.Text, -1) {
		i := 2
		if m[2] < 0 {
			i = 4
		}
		add(p.Text[m[i]:m[i+1]], at(m[i]), "code", "a code that signs somebody in, without unlocking the phone", Hints, "")
	}
	street := address
	if lang != "en" {
		street = abroad
	}
	for _, m := range street.FindAllStringIndex(p.Text, -1) {
		add(p.Text[m[0]:m[1]], at(m[0]), "place", "where they are going", Hints, "")
	}
	return out
}

// show lays a message out the way a locked phone would.
func show(m *message.Message, samples map[string][]string, variant int) []Part {
	fill := func(where, s string) string {
		bs := message.Branches(s)
		s = message.Fill(bs[variant%len(bs)], func(v message.Var) string {
			if x := sample(v, supplied(m, where, v, samples), variant); x != "Tuesday" || m.Language() == "en" {
				return x
			}
			return "12/05"
		})
		return strings.TrimSpace(s)
	}
	var out []Part
	add := func(where, text string, always bool, iphone, android int) {
		if text = fill(where, text); text != "" {
			out = append(out, Part{where, text, always, iphone, android})
		}
	}
	switch m.Channel {
	case message.Email:
		add("sender name", m.From, true, TitleLimit, TitleLimit)
		add("subject", m.Subject, false, 2*TitleLimit, AndroidLimit)
		preview := m.Preheader
		if preview == "" {
			preview = message.Strip(m.Body)
		}
		add("preview text", preview, false, 120, AndroidLimit)
	default:
		name := "app name"
		if m.Channel == message.SMS {
			name = "sender name"
		}
		add(name, m.From, true, TitleLimit, TitleLimit)
		add("title", m.Title, false, TitleLimit, TitleLimit)
		add("subtitle", m.Subtitle, false, TitleLimit, TitleLimit)
		add("body", m.Body, false, IPhoneLimit, AndroidLimit)
	}
	for _, b := range m.Buttons {
		add("button", b, false, TitleLimit, TitleLimit)
	}
	return out
}

func texts(m *message.Message) [][2]string {
	name := "sender name"
	if m.Channel == message.Push {
		name = "app name"
	}
	body, preview := "body", "preview text"
	out := [][2]string{{name, m.From}, {"title", m.Title}, {"subtitle", m.Subtitle}, {"subject", m.Subject}, {preview, m.Preheader}}
	if m.Channel == message.Email {
		body = preview
	}
	if m.Channel != message.Email || m.Preheader == "" {
		out = append(out, [2]string{body, m.Body})
	}
	for _, b := range m.Buttons {
		out = append(out, [2]string{"button", b})
	}
	return out
}

// variants is how many ways a message has to be filled in to see all of its
// wording and every sample at least once.
func variants(m *message.Message, samples map[string][]string) int {
	n := 1
	for _, t := range texts(m) {
		bs := message.Branches(t[1])
		n = max(n, len(bs))
		for _, b := range bs {
			for _, v := range message.Vars(b) {
				if s := supplied(m, t[0], v, samples); len(s) > 0 {
					n = max(n, len(s)*len(bs))
				}
			}
		}
	}
	return min(n, 500)
}
