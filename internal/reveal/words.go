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

// Topics returns the built-in list for a language, or nil if it has none.
func Topics(lang string) []Topic {
	var out []Topic
	if err := json.Unmarshal(topicsJSON, &out); err != nil {
		panic(err)
	}
	if lang == "en" {
		return out
	}
	l := languages[lang]
	if l == nil {
		return nil
	}
	for i := range out {
		out[i].Tells, out[i].Hints = l.Tells[out[i].Key], l.Hints[out[i].Key]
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
	lang   string
	whole  string // for scripts that put no spaces between words
	squash string
}

type token struct {
	raw, low   string
	german     string // as low, with ü written ue
	start, end int    // in runes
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
			out = append(out, token{raw: b.String(), low: fold(b.String(), false), german: fold(b.String(), true), start: start, end: end})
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
			if elided[strings.ToLower(b.String())] {
				flush(i) // l'asile is two words
			}
		default:
			flush(i)
		}
	}
	flush(len(rs))
	return out
}

// elided are the short words that French and Italian join to the next one.
var elided = map[string]bool{"l": true, "d": true, "j": true, "n": true, "s": true, "c": true, "m": true, "t": true, "qu": true,
	"un": true, "all": true, "dell": true, "nell": true, "sull": true, "dall": true}

var plain = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "œ", "oe", "æ", "ae", "ß", "ss")

var german = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue")

// fold puts a word in lower case without its accents, which people leave out
// of text messages. German writes ü as ue, and dropping the dots would turn
// schwül, which is about the weather, into something else.
func fold(s string, de bool) string {
	s = strings.ToLower(s)
	// Accents may be separate characters that follow the letter.
	s = strings.NewReplacer("a\u0308", "ä", "o\u0308", "ö", "u\u0308", "ü").Replace(s)
	if de {
		s = german.Replace(s)
	}
	s = plain.Replace(s)
	return strings.Map(func(r rune) rune {
		if r >= 0x300 && r <= 0x36F {
			return -1
		}
		return r
	}, s)
}

func unspaced(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	})
}

// at reports whether the term is found at a word.
func (t *term) at(ts []token, i int) bool {
	if i+len(t.words) > len(ts) {
		return false
	}
	for j, w := range t.words {
		have := ts[i+j].low
		switch {
		case t.exact:
			have = ts[i+j].raw
		case t.lang == "de":
			have = ts[i+j].german
		}
		if have != w && !(t.prefix && j == len(t.words)-1 && strings.HasPrefix(have, w)) {
			return false
		}
	}
	return true
}

func compile(word string, topic *Topic, tells, own bool, lang string) (term, error) {
	t := term{topic: topic, tells: tells, own: own, lang: lang}
	t.prefix = strings.HasSuffix(word, "*")
	word = strings.TrimSuffix(word, "*")
	t.exact = !own && word != strings.ToLower(word)
	if own && unspaced(word) {
		t.whole = word
	}
	for _, k := range tokens(word) {
		w := k.low
		if lang == "de" {
			w = k.german
		}
		t.squash += w
		if t.exact {
			w = k.raw
		}
		t.words = append(t.words, w)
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
	for lang := range languages {
		for _, t := range Topics(lang) {
			if lang == "en" {
				l.topics[t.Key] = &t
			}
			for i, list := range [][]string{t.Tells, t.Hints} {
				for _, w := range list {
					c, err := compile(w, &t, i == 0, false, lang)
					if err != nil {
						return nil, err
					}
					l.terms = append(l.terms, c)
				}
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
			c, err := compile(w, t, true, true, "")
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
		if a.own != b.own {
			return a.own
		}
		return a.lang < b.lang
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
// for the name of a sender or an app, which is often English wherever it is.
func (l *lexicon) find(text, lang string, name bool) []match {
	applies := func(t *term) bool { return t.own || t.lang == lang || name && t.lang == "en" }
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
		letters := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r >= 0x300 && r <= 0x36F {
				return r
			}
			return -1
		}, text[from:to])
		low, de := fold(letters, false), fold(letters, true)
		best := -1
		for i, t := range l.terms {
			flat := low
			if t.lang == "de" {
				flat = de
			}
			if !t.tells || !applies(&t) || !t.own && len(t.squash) < 6 || !strings.Contains(flat, t.squash) {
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
		if !applies(&t) {
			continue
		}
		if t.whole != "" {
			for from := 0; ; {
				i := strings.Index(text[from:], t.whole)
				if i < 0 {
					break
				}
				start := len([]rune(text[:from+i]))
				claim(t, start, start+len([]rune(t.whole)), false)
				from += i + len(t.whole)
			}
			continue
		}
		for i := range ts {
			if t.at(ts, i) {
				claim(t, ts[i].start, ts[i+len(t.words)-1].end, false)
			}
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
