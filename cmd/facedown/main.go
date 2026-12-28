// Command facedown shows what notifications tell anyone who can see a locked
// phone.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/navingamage/facedown/internal/demo"
	"github.com/navingamage/facedown/internal/message"
	"github.com/navingamage/facedown/internal/report"
	"github.com/navingamage/facedown/internal/reveal"
)

// Version is set at build time.
var Version = "dev"

const usage = `facedown shows what your notifications tell anyone who can see a locked phone.

  facedown check [file]...     judge the messages, or those in facedown.json
      --strict                 fail on hints too
      --all                    show the messages that are fine as well
      --match <pattern>        which entries of a strings file are messages
      --json                   print the report as JSON
  facedown preview [file]...   draw them on locked phones, as a web page
      -o <file>                (default facedown.html)
      --match <pattern>
  facedown words               list what it looks for
  facedown demo                two built-in sets, one careless and one discreet
  facedown version

Files can be .json, .eml, .strings, .xcstrings, or Android strings .xml.

Exit status: 0 nothing is given away, 1 something is, 2 it could not run.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errw, usage)
		return 2
	}
	switch args[0] {
	case "check", "preview":
		return judge(args[0], args[1:], out, errw)
	case "words":
		words(out)
		return 0
	case "demo":
		return runDemo(out, errw)
	case "version", "--version":
		fmt.Fprintln(out, Version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	}
	fmt.Fprintf(errw, "facedown: unknown command %q, try: facedown help\n", args[0])
	return 2
}

func judge(name string, args []string, out, errw io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(errw, "facedown:", err)
		return 2
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(errw)
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	pattern := fs.String("match", "", "")
	var strict, all, asJSON bool
	var page string
	if name == "check" {
		fs.BoolVar(&strict, "strict", false, "")
		fs.BoolVar(&all, "all", false, "")
		fs.BoolVar(&asJSON, "json", false, "")
	} else {
		fs.StringVar(&page, "o", "facedown.html", "")
	}
	var files []string
	for { // flags may come after the files
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		files = append(files, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(files) == 0 {
		if _, err := os.Stat("facedown.json"); err != nil {
			return fail(errors.New("give the files that hold your messages, or list them in facedown.json"))
		}
		files = []string{"facedown.json"}
	}
	match := message.DefaultMatch
	if *pattern != "" {
		var err error
		if match, err = regexp.Compile(*pattern); err != nil {
			return fail(err)
		}
	}
	set, err := message.Load(files, match)
	if err != nil {
		return fail(err)
	}
	rep, err := reveal.Check(set)
	if err != nil {
		return fail(err)
	}
	switch {
	case page != "":
		var b bytes.Buffer
		if err := report.HTML(&b, rep); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(page, b.Bytes(), 0o644); err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "%s: %d messages\n", page, len(rep.Results))
		return 0
	case asJSON:
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		e.SetEscapeHTML(false)
		if err := e.Encode(rep); err != nil {
			return fail(err)
		}
	default:
		report.Text(out, rep, isTerminal(out), all)
	}
	if rep.Failed(strict) {
		return 1
	}
	return 0
}

func words(out io.Writer) {
	for _, t := range reveal.Topics() {
		fmt.Fprintf(out, "%s: %s\n", t.Key, t.Learns)
		for _, l := range []struct {
			name string
			list []string
		}{{"tells", t.Tells}, {"hints", t.Hints}} {
			for i, line := range report.Wrap(strings.Join(l.list, ", "), 68) {
				if i > 0 {
					l.name = ""
				}
				fmt.Fprintf(out, "  %-6s %s\n", l.name, line)
			}
		}
		fmt.Fprintln(out)
	}
}

func runDemo(out, errw io.Writer) int {
	dir, err := os.MkdirTemp("", "facedown-")
	if err != nil {
		fmt.Fprintln(errw, "facedown:", err)
		return 2
	}
	defer os.RemoveAll(dir)
	for _, name := range []string{"careless", "discreet"} {
		raw, err := demo.Files.ReadFile(name + ".json")
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name+".json"), raw, 0o600)
		}
		if err != nil {
			fmt.Fprintln(errw, "facedown:", err)
			return 2
		}
		fmt.Fprintf(out, "%s messages\n", name)
		if code := judge("check", []string{filepath.Join(dir, name+".json"), "--all"}, out, errw); code == 2 {
			return 2
		}
	}
	return 0
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
