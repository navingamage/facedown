package message

import (
	"regexp"
	"strconv"
	"strings"
)

// Var is a placeholder that is filled in when the message is sent.
type Var struct {
	Raw  string // as written, braces and all
	Name string // lower case, or empty when it has none
	Pos  string // which one it is, when it has no name: 1 for the first %@ and for %1$s
}

var placeholder = regexp.MustCompile(`\{\{\{?[#/&^>]?\s*([^{}]*?)\s*\}?\}\}|<%[=-]?\s*(.*?)\s*-?%>|\$\{([^{}]*)\}|[%#]\{([^{}]*)\}|%\(([^()]*)\)[sd]|\[\[([^\[\]]*)\]\]|\{([A-Za-z_][\w.\-]*|\d+)\}|(%(?:\d+\$)?(?:\.\d+)?l*[@sdfiu])`)

// Vars finds the placeholders in a template.
func Vars(s string) []Var {
	var out []Var
	Fill(s, func(v Var) string {
		out = append(out, v)
		return ""
	})
	return out
}

var numbered = regexp.MustCompile(`^%(\d+)\$|^\{+\s*(\d+)\s*\}+$`)

func varName(m []string) string {
	for _, n := range m[1 : len(m)-1] {
		if n == "" {
			continue
		}
		n, _, _ = strings.Cut(n, "|") // a filter, as in {{ name | upper }}
		n = strings.TrimSpace(n)
		if strings.Trim(n, "0123456789") == "" {
			return ""
		}
		return strings.ToLower(n)
	}
	return ""
}

// Fill replaces every placeholder with what fill returns for it.
func Fill(s string, fill func(Var) string) string {
	n := 0
	return placeholder.ReplaceAllStringFunc(s, func(raw string) string {
		v := Var{Raw: raw, Name: varName(placeholder.FindStringSubmatch(raw))}
		if v.Name == "" {
			if m := numbered.FindStringSubmatch(raw); m != nil {
				v.Pos = m[1] + m[2]
			} else {
				n++
				v.Pos = strconv.Itoa(n)
			}
		}
		return fill(v)
	})
}

// Branches spreads out plural and select blocks, so that wording used only in
// some cases is looked at too: {n, plural, one {a visit} other {# visits}}.
func Branches(s string) []string {
	out := []string{""}
	for s != "" {
		start, inner, rest := block(s)
		if start < 0 {
			for i := range out {
				out[i] += s
			}
			break
		}
		var next []string
		for _, o := range out {
			for _, choice := range choices(inner) {
				for _, c := range Branches(choice) {
					if len(next) < 32 {
						next = append(next, o+s[:start]+c)
					}
				}
			}
		}
		out, s = next, rest
	}
	return out
}

var icu = regexp.MustCompile(`\{\s*[\w.]+\s*,\s*(?:plural|select|selectordinal)\s*,`)

func block(s string) (start int, inner, rest string) {
	m := icu.FindStringIndex(s)
	if m == nil {
		return -1, "", ""
	}
	depth := 1
	for i := m[1]; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return m[0], s[m[1]:i], s[i+1:]
			}
		}
	}
	return -1, "", ""
}

func choices(s string) []string {
	var out []string
	depth, from := 0, 0
	for i := range len(s) {
		switch s[i] {
		case '{':
			if depth == 0 {
				from = i + 1
			}
			depth++
		case '}':
			if depth--; depth == 0 {
				out = append(out, strings.ReplaceAll(s[from:i], "#", "3"))
			}
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}
