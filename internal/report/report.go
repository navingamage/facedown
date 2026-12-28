// Package report prints what a locked phone gives away.
package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/navingamage/facedown/internal/message"
	"github.com/navingamage/facedown/internal/reveal"
)

const width = 46

// Text writes the report for a person to read. Messages that say nothing are
// only counted, unless all is set.
func Text(w io.Writer, r *reveal.Report, colour, all bool) {
	paint := func(code, s string) string {
		if !colour {
			return s
		}
		return code + s + "\x1b[0m"
	}
	const red, yellow, green, dim, bold = "\x1b[31m", "\x1b[33m", "\x1b[32m", "\x1b[2m", "\x1b[1m"

	names := map[string]bool{}
	for _, x := range r.Results {
		if (len(x.Findings) == 0 || x.OnlyNameless()) && !all {
			continue
		}
		place := kinds[x.Channel]
		if x.File != "" {
			place += "  " + x.File
			if x.Line > 0 {
				place += fmt.Sprintf(":%d", x.Line)
			}
		}
		fmt.Fprintf(w, "\n%s  %s\n", paint(bold, name(x)), paint(dim, place))
		box(w, x)
		if len(x.Findings) == 0 {
			fmt.Fprintf(w, "  %s says nothing private\n", paint(green, "✓"))
		}
		for _, f := range x.Findings {
			mark, code := "✗", red
			if f.Level == reveal.Hints {
				mark, code = "!", yellow
			}
			fmt.Fprintf(w, "  %s %q in the %s: %s\n", paint(code, mark), f.Word, f.Where, f.Learns)
			if f.Always {
				names[x.ID] = true
				fmt.Fprintf(w, "    %s\n", paint(dim, "shown even when previews are turned off"))
			}
			if f.Note != "" {
				fmt.Fprintf(w, "    %s\n", paint(dim, f.Note))
			}
		}
		if x.Instead != "" {
			fmt.Fprintf(w, "  %s %s\n", paint(green, "say instead:"), x.Instead)
		}
	}

	if !all {
		nameless(w, r, func(s string) string { return paint(yellow, s) })
	}
	if len(names) > 0 {
		fmt.Fprintf(w, "\n  → The name a message comes from is always on show. Send under one that means\n    nothing to a stranger, such as initials or a first name.\n")
	}
	for _, n := range notes(r) {
		for i, l := range Wrap(n, 76) {
			if i == 0 {
				fmt.Fprintf(w, "\n  %s %s\n", paint(yellow, "!"), l)
			} else {
				fmt.Fprintf(w, "    %s\n", l)
			}
		}
	}
	fmt.Fprintf(w, "\n  %s\n\n", Summary(r))
}

// nameless lists in brief the messages with placeholders nobody has explained.
// Phone apps have many, and a block for each would bury the rest.
func nameless(w io.Writer, r *reveal.Report, mark func(string) string) {
	first := ""
	for _, x := range r.Results {
		if !x.OnlyNameless() {
			continue
		}
		var words []string
		for _, f := range x.Findings {
			words = append(words, f.Word)
		}
		if first == "" {
			first = x.ID + "." + strings.TrimSuffix(strings.TrimPrefix(x.Findings[0].Note[strings.LastIndex(x.Findings[0].Note, "."):], "."), `"`)
			fmt.Fprintf(w, "\n  %s These have placeholders with no name, so nobody can say what they will show:\n", mark("!"))
		}
		fmt.Fprintf(w, "      %s  %s\n", name(x), strings.Join(words, " "))
	}
	if first != "" {
		fmt.Fprintf(w, "    List the real values under samples in facedown.json: {%q: [\"...\"]}\n", first)
	}
}

// notes are what a reader should know about the check itself.
func notes(r *reveal.Report) []string {
	var out []string
	for _, a := range r.Unused {
		out = append(out, "nothing needs this allowance any more: "+a)
	}
	if r.Foreign > 0 {
		out = append(out, fmt.Sprintf("%d in languages without built-in words, checked only for amounts, codes, placeholders and your own words", r.Foreign))
	}
	if r.Known > 0 {
		out = append(out, fmt.Sprintf("%d known from the baseline and left out", r.Known))
	}
	if r.Settled > 0 {
		out = append(out, fmt.Sprintf("%d in the baseline have been put right: write it again so they cannot come back", r.Settled))
	}
	for _, s := range r.Skipped {
		out = append(out, "could not be read: "+s)
	}
	return out
}

var kinds = map[message.Channel]string{message.Push: "push", message.SMS: "text message", message.Email: "email"}

// Summary is the one line verdict.
func Summary(r *reveal.Report) string {
	tells, hints := 0, 0
	for _, x := range r.Results {
		switch x.Worst() {
		case reveal.Tells:
			tells++
		case reveal.Hints:
			hints++
		}
	}
	n := len(r.Results)
	s := fmt.Sprintf("%d of %d messages give something away on a locked phone", tells, n)
	if tells == 1 {
		s = fmt.Sprintf("1 of %d messages gives something away on a locked phone", n)
		if n == 1 {
			s = "The message gives something away on a locked phone"
		}
	}
	if tells == 0 {
		s = fmt.Sprintf("None of %d messages gives anything away on a locked phone", n)
		if n == 1 {
			s = "The message gives nothing away on a locked phone"
		}
	}
	if hints > 0 {
		s += fmt.Sprintf(", and %d might", hints)
	}
	return s + "."
}

func box(w io.Writer, r *reveal.Result) {
	fmt.Fprintf(w, "  ┌%s┐\n", strings.Repeat("─", width+2))
	for _, p := range r.Parts {
		if p.Where == "button" {
			continue
		}
		for _, l := range Wrap(Cut(p.Text, max(p.IPhone, p.Android)), width) {
			fmt.Fprintf(w, "  │ %s%s │\n", l, strings.Repeat(" ", max(0, width-len([]rune(l)))))
		}
	}
	var buttons []string
	for _, p := range r.Parts {
		if p.Where == "button" {
			buttons = append(buttons, "["+p.Text+"]")
		}
	}
	for _, l := range Wrap(strings.Join(buttons, " "), width) {
		fmt.Fprintf(w, "  │ %s%s │\n", l, strings.Repeat(" ", max(0, width-len([]rune(l)))))
	}
	fmt.Fprintf(w, "  └%s┘\n", strings.Repeat("─", width+2))
}

// Cut shortens text the way a phone does.
func Cut(s string, limit int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= limit {
		return string(r)
	}
	return strings.TrimSpace(string(r[:limit-1])) + "…"
}

// Wrap breaks text into lines.
func Wrap(s string, width int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		for len([]rune(word)) > width {
			if line != "" {
				out = append(out, line)
				line = ""
			}
			r := []rune(word)
			out = append(out, string(r[:width]))
			word = string(r[width:])
		}
		switch {
		case line == "":
			line = word
		case len([]rune(line))+1+len([]rune(word)) <= width:
			line += " " + word
		default:
			out = append(out, line)
			line = word
		}
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}
