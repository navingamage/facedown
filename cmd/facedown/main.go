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
	"runtime/debug"
	"strings"

	"github.com/navingamage/facedown/internal/demo"
	"github.com/navingamage/facedown/internal/message"
	"github.com/navingamage/facedown/internal/report"
	"github.com/navingamage/facedown/internal/reveal"
)

// Version is set at build time. A copy from `go install` knows its own.
var Version = "dev"

const usage = `facedown shows what your notifications tell anyone who can see a locked phone.

  facedown check [file]...     judge the messages in files or whole folders, or
                               those named in facedown.json
      --strict                 fail on hints too
      --all                    show the messages that are fine as well
      --match <pattern>        which entries of a strings file are messages
      --baseline <file>        leave out what this file already lists
      --html <file>            also draw them on locked phones, as a web page
      --json                   print the report as JSON
  facedown preview [file]...   draw them on locked phones, as a web page
      -o <file>                (default facedown.html)
      --match <pattern>
  facedown baseline [file]...  list what is found now, to fail only on new ones
      -o <file>                (default facedown.baseline.json)
  facedown try "<text>"        judge one message without a file
      --from, --title <text>
      --channel push|sms|email (default push)
      --lang <code>
  facedown words               list what it looks for
      --lang <code>            in another language
  facedown demo                two built-in sets, one careless and one discreet
  facedown version

Reads .json (its own or translations), .yml, .arb, .po, .properties, .strings,
.xcstrings, Android strings .xml and .eml.

Exit status: 0 nothing is given away, 1 something is, 2 it could not run.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errw, usage)
		return 2
	}
	switch args[0] {
	case "check", "preview", "baseline":
		return judge(args[0], args[1:], out, errw)
	case "try":
		return try(args[1:], out, errw)
	case "words":
		return words(args[1:], out, errw)
	case "demo":
		return runDemo(out, errw)
	case "version", "--version":
		fmt.Fprintln(out, version())
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	}
	fmt.Fprintf(errw, "facedown: unknown command %q, try: facedown help\n", args[0])
	return 2
}

func version() string {
	if Version == "dev" {
		if b, ok := debug.ReadBuildInfo(); ok && b.Main.Version != "" && b.Main.Version != "(devel)" {
			return b.Main.Version
		}
	}
	return Version
}

// parse lets flags come after the files. It returns -1 to carry on.
func parse(fs *flag.FlagSet, args []string, errw io.Writer) ([]string, int) {
	fs.SetOutput(errw)
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	var files []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0
			}
			return nil, 2
		}
		if fs.NArg() == 0 {
			return files, -1
		}
		files = append(files, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func judge(name string, args []string, out, errw io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(errw, "facedown:", err)
		return 2
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	pattern := fs.String("match", "", "")
	var strict, all, asJSON bool
	var page, known string
	switch name {
	case "check":
		fs.BoolVar(&strict, "strict", false, "")
		fs.BoolVar(&all, "all", false, "")
		fs.BoolVar(&asJSON, "json", false, "")
		fs.StringVar(&page, "html", "", "")
		fs.StringVar(&known, "baseline", "", "")
	case "preview":
		fs.StringVar(&page, "o", "facedown.html", "")
	case "baseline":
		fs.StringVar(&known, "o", "facedown.baseline.json", "")
	}
	files, code := parse(fs, args, errw)
	if code >= 0 {
		return code
	}
	if len(files) == 0 {
		if _, err := os.Stat("facedown.json"); err != nil {
			return fail(errors.New("give the files or the folder that hold your messages, such as: facedown check ."))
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
	if len(set.Messages) == 0 {
		for _, s := range set.Skipped {
			fmt.Fprintln(errw, "facedown: could not read", s)
		}
		return fail(errors.New("no messages were found. In a strings file, use --match to say which entries are messages, such as --match 'alerts'"))
	}
	rep, err := reveal.Check(set)
	if err != nil {
		return fail(err)
	}
	if name == "baseline" {
		b, err := json.MarshalIndent(rep.Baseline(), "", "  ")
		if err != nil {
			return fail(err)
		}
		if err := os.WriteFile(known, append(b, '\n'), 0o644); err != nil {
			return fail(err)
		}
		fmt.Fprintf(out, "%s: %d findings\nfrom now on: facedown check --baseline %s\n", known, len(rep.Baseline()), known)
		return 0
	}
	if known != "" {
		raw, err := os.ReadFile(known)
		if err != nil {
			return fail(err)
		}
		var list []reveal.Known
		if err := json.Unmarshal(raw, &list); err != nil {
			return fail(fmt.Errorf("%s: %w", known, err))
		}
		rep.Without(list)
	}
	if page != "" {
		var b bytes.Buffer
		if err := report.HTML(&b, rep); err != nil {
			return fail(err)
		}
		if err := os.WriteFile(page, b.Bytes(), 0o644); err != nil {
			return fail(err)
		}
		if name == "preview" {
			fmt.Fprintf(out, "%s: %d messages\n", page, len(rep.Results))
			return 0
		}
	}
	onGitHub(errw, func(w io.Writer) { report.Markdown(w, rep) }, func() { report.Annotate(errw, rep) })
	if asJSON {
		e := json.NewEncoder(out)
		e.SetIndent("", "  ")
		e.SetEscapeHTML(false)
		if err := e.Encode(rep); err != nil {
			return fail(err)
		}
	} else {
		report.Text(out, rep, isTerminal(out), all)
	}
	if rep.Failed(strict) {
		return 1
	}
	return 0
}

func try(args []string, out, errw io.Writer) int {
	m := &message.Message{ID: "your message"}
	fs := flag.NewFlagSet("try", flag.ContinueOnError)
	fs.StringVar(&m.From, "from", "", "")
	fs.StringVar(&m.Title, "title", "", "")
	fs.StringVar(&m.Lang, "lang", "", "")
	channel := fs.String("channel", "push", "")
	text, code := parse(fs, args, errw)
	if code >= 0 {
		return code
	}
	if len(text) == 0 && m.Title == "" {
		fmt.Fprintln(errw, `facedown: give the message, such as: facedown try "Your test results are ready"`)
		return 2
	}
	m.Body = strings.Join(text, " ")
	switch m.Channel = message.Channel(*channel); m.Channel {
	case message.Email:
		m.Subject, m.Title = m.Title, ""
	case message.Push, message.SMS:
	default:
		fmt.Fprintln(errw, "facedown: --channel has to be push, sms or email")
		return 2
	}
	rep, err := reveal.Check(&message.Set{Messages: []*message.Message{m}})
	if err != nil {
		fmt.Fprintln(errw, "facedown:", err)
		return 2
	}
	report.Text(out, rep, isTerminal(out), true)
	if rep.Failed(false) {
		return 1
	}
	return 0
}

// onGitHub writes a summary and marks the lines when run by GitHub Actions.
func onGitHub(errw io.Writer, summary func(io.Writer), annotate func()) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return
	}
	annotate()
	name := os.Getenv("GITHUB_STEP_SUMMARY")
	if name == "" {
		return
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(errw, "facedown: could not write the summary:", err)
		return
	}
	defer f.Close()
	summary(f)
}

func words(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("words", flag.ContinueOnError)
	lang := fs.String("lang", "en", "")
	if _, code := parse(fs, args, errw); code >= 0 {
		return code
	}
	topics := reveal.Topics(*lang)
	if topics == nil {
		var have []string
		for _, l := range reveal.Languages() {
			have = append(have, l[0]+" "+l[1])
		}
		fmt.Fprintf(errw, "facedown: there are no words for %q yet, only %s\n", *lang, strings.Join(have, ", "))
		return 2
	}
	for _, t := range topics {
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
	return 0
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
		if code := judge("check", []string{filepath.Join(dir, name+".json"), "--all"}, inside{out, dir + string(filepath.Separator)}, errw); code == 2 {
			return 2
		}
	}
	return 0
}

// inside leaves the name of a temporary folder out of what is printed.
type inside struct {
	io.Writer
	dir string
}

func (i inside) Write(b []byte) (int, error) {
	if _, err := i.Writer.Write(bytes.ReplaceAll(b, []byte(i.dir), nil)); err != nil {
		return 0, err
	}
	return len(b), nil
}

func isTerminal(w io.Writer) bool {
	if i, ok := w.(inside); ok {
		w = i.Writer
	}
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
