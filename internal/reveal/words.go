// Package reveal works out what a message on a locked phone tells whoever is
// looking at it.
package reveal

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

//go:embed topics.json
var topicsJSON []byte

// Topic is something a person may need to keep to themself.
type Topic struct {
	Key    string   `json:"key"`
	Learns string   `json:"learns"`
	Tells  []string `json:"tells"` // gives it away
	Hints  []string `json:"hints"` // might, depending on the rest
}

// Topics returns the built-in list.
func Topics() []Topic {
	var out []Topic
	if err := json.Unmarshal(topicsJSON, &out); err != nil {
		panic(err)
	}
	return out
}

type term struct {
	words  []string
	prefix bool // the last word may go on
	exact  bool // capitals matter
	topic  *Topic
	tells  bool
	own    bool // supplied by the user, so it applies in any language
	squash string
}

type token struct {
	raw, low   string
	start, end int // in runes
}

// tokens splits text into words. An apostrophe belongs to its word and is
// dropped, so women's and womens are the same.
func tokens(s string) []token {
	var out []token
	var b strings.Builder
	start := -1
	rs := []rune(s)
	flush := func(end int) {
		if start >= 0 && b.Len() > 0 {
			out = append(out, token{raw: b.String(), low: strings.ToLower(b.String()), start: start, end: end})
		}
		b.Reset()
		start = -1
	}
	for i, r := range rs {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r):
			if start < 0 {
				start = i
			}
			b.WriteRune(r)
		case (r == '\'' || r == '’') && start >= 0 && i+1 < len(rs) && unicode.IsLetter(rs[i+1]):
		default:
			flush(i)
		}
	}
	flush(len(rs))
	return out
}

func compile(word string, topic *Topic, tells, own bool) (term, error) {
	t := term{topic: topic, tells: tells, own: own}
	t.prefix = strings.HasSuffix(word, "*")
	word = strings.TrimSuffix(word, "*")
	t.exact = !own && word != strings.ToLower(word)
	for _, k := range tokens(word) {
		if t.exact {
			t.words = append(t.words, k.raw)
		} else {
			t.words = append(t.words, k.low)
		}
		t.squash += k.low
	}
	if len(t.words) == 0 {
		return t, fmt.Errorf("%q is not a word", word)
	}
	return t, nil
}

// lexicon is every term, longest first, so "womens shelter" is found before
// "shelter".
type lexicon struct {
	terms  []term
	topics map[string]*Topic
}

func newLexicon(own map[string][]string) (*lexicon, error) {
	l := &lexicon{topics: map[string]*Topic{}}
	for _, t := range Topics() {
		l.topics[t.Key] = &t
		for i, list := range [][]string{t.Tells, t.Hints} {
			for _, w := range list {
				c, err := compile(w, &t, i == 0, false)
				if err != nil {
					return nil, err
				}
				l.terms = append(l.terms, c)
			}
		}
	}
	for key, list := range own {
		t := l.topics[key]
		if t == nil {
			var keys []string
			for k := range l.topics {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return nil, fmt.Errorf("words: there is no topic called %q, choose from: %s", key, strings.Join(keys, ", "))
		}
		for _, w := range list {
			c, err := compile(w, t, true, true)
			if err != nil {
				return nil, fmt.Errorf("words: %w", err)
			}
			l.terms = append(l.terms, c)
		}
	}
	sort.SliceStable(l.terms, func(i, j int) bool {
		a, b := l.terms[i], l.terms[j]
		if len(a.words) != len(b.words) {
			return len(a.words) > len(b.words)
		}
		return a.own && !b.own
	})
	return l, nil
}

type match struct {
	term
	text       string
	start, end int
	link       bool
}

var link = regexp.MustCompile(`(?i)\b(?:https?://)?((?:[a-z0-9\-]+\.)+[a-z]{2,})(/[^\s]*)?`)

var joined = regexp.MustCompile(`[\p{L}\d_\-]+`)

// find returns the terms in a text, never two over the same words. name is set
// for the name of a sender or an app.
func (l *lexicon) find(text string, english, name bool) []match {
	rs := []rune(text)
	taken := make([]bool, len(rs)+1)
	var out []match
	claim := func(t term, start, end int, link bool) {
		for i := start; i < end; i++ {
			if taken[i] {
				return
			}
		}
		for i := start; i < end; i++ {
			taken[i] = true
		}
		out = append(out, match{term: t, text: string(rs[start:end]), start: start, end: end, link: link})
	}

	// inside looks for a term within words that have been run together.
	inside := func(from, to int, link bool) {
		flat := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, text[from:to])
		best := -1
		for i, t := range l.terms {
			if !t.tells || !t.own && (!english || len(t.squash) < 6) || !strings.Contains(flat, t.squash) {
				continue
			}
			if best < 0 || len(t.squash) > len(l.terms[best].squash) {
				best = i
			}
		}
		if best >= 0 {
			claim(l.terms[best], len([]rune(text[:from])), len([]rune(text[:to])), link)
		}
	}
	for _, m := range link.FindAllStringIndex(text, -1) {
		inside(m[0], m[1], true)
	}

	ts := tokens(text)
	for _, t := range l.terms {
		if !t.own && !english {
			continue
		}
	next:
		for i := 0; i+len(t.words) <= len(ts); i++ {
			for j, w := range t.words {
				have := ts[i+j].low
				if t.exact {
					have = ts[i+j].raw
				}
				if have != w && !(t.prefix && j == len(t.words)-1 && strings.HasPrefix(have, w)) {
					continue next
				}
			}
			claim(t, ts[i].start, ts[i+len(t.words)-1].end, false)
		}
	}
	// A text message can only come from eleven characters, so names lose their
	// spaces there: HarborRefuge.
	if name {
		for _, m := range joined.FindAllStringIndex(text, -1) {
			inside(m[0], m[1], false)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out
}
