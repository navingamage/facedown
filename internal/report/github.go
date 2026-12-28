package report

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/navingamage/facedown/internal/reveal"
)

// Markdown writes the summary GitHub shows under a run.
func Markdown(w io.Writer, r *reveal.Report) {
	fmt.Fprintf(w, "### What a locked phone gives away\n\n%s\n", Summary(r))
	head := false
	unnamed := 0
	for _, x := range r.Results {
		if x.OnlyNameless() {
			unnamed++
			continue
		}
		for _, f := range x.Findings {
			if !head {
				fmt.Fprint(w, "\n| | Message | What shows | What a stranger learns | Say instead |\n|---|---|---|---|---|\n")
				head = true
			}
			mark := "❌"
			if f.Level == reveal.Hints {
				mark = "⚠️"
			}
			fmt.Fprintf(w, "| %s | %s | %s in the %s | %s | %s |\n", mark, cell(name(x)), cell(f.Word), f.Where, cell(f.Learns), cell(x.Instead))
		}
	}
	if unnamed > 0 {
		fmt.Fprintf(w, "\n%d more have placeholders with no name, so nobody can say what they will show.\n", unnamed)
	}
	for _, n := range notes(r) {
		fmt.Fprintf(w, "\n%s\n", cell(n))
	}
}

func cell(s string) string {
	return strings.NewReplacer("|", `\|`, "<", "&lt;", "\n", " ", "`", "'", "[", `\[`, "@", "@\u200b").Replace(s)
}

func name(x *reveal.Result) string {
	if x.Lang != "" {
		return x.ID + " (" + x.Lang + ")"
	}
	return x.ID
}

// Annotate marks the lines of the files that hold the messages.
func Annotate(w io.Writer, r *reveal.Report) {
	text := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	value := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
	for _, x := range r.Results {
		if x.OnlyNameless() {
			continue // GitHub shows ten at most, and these would crowd out the rest
		}
		for _, f := range x.Findings {
			kind := "error"
			if f.Level == reveal.Hints {
				kind = "warning"
			}
			place := "file=" + value.Replace(filepath.ToSlash(x.File))
			if f.Line > 0 {
				place += fmt.Sprintf(",line=%d", f.Line)
			}
			say := fmt.Sprintf("%q in the %s: %s.", f.Word, f.Where, f.Learns)
			if x.Instead != "" {
				say += " Say instead: " + x.Instead
			}
			fmt.Fprintf(w, "::%s %s,title=%s::%s\n", kind, place, value.Replace("Seen on a locked phone ("+name(x)+")"), text.Replace(say))
		}
	}
}
