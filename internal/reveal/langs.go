package reveal

import (
	"embed"
	"encoding/json"
	"path"
	"sort"
	"strings"

	"github.com/navingamage/facedown/internal/message"
)

//go:embed words
var wordFiles embed.FS

// language is the words of one language, and what to say in it instead. The
// English words are in topics.json, beside the names of the topics.
type language struct {
	Code  string
	Name  string              `json:"name"`
	Tells map[string][]string `json:"tells"` // by topic
	Hints map[string][]string `json:"hints"`
	About map[string][]string `json:"about"` // what a message is for: time, money or code
	Open  map[string]string   `json:"open"`  // by channel
	Say   map[string]string   `json:"say"`
	about map[string][]term
}

var languages = loadLanguages()

func loadLanguages() map[string]*language {
	list, err := wordFiles.ReadDir("words")
	if err != nil {
		panic(err)
	}
	out := map[string]*language{}
	for _, e := range list {
		raw, err := wordFiles.ReadFile(path.Join("words", e.Name()))
		if err != nil {
			panic(err)
		}
		l := &language{Code: strings.TrimSuffix(e.Name(), ".json"), about: map[string][]term{}}
		if err := json.Unmarshal(raw, l); err != nil {
			panic(e.Name() + ": " + err.Error())
		}
		for what, words := range l.About {
			for _, w := range words {
				t, err := compile(w, nil, false, false, l.Code)
				if err != nil {
					panic(e.Name() + ": " + err.Error())
				}
				l.about[what] = append(l.about[what], t)
			}
		}
		out[l.Code] = l
	}
	return out
}

// Languages lists the codes and names of the languages with built-in words.
func Languages() [][2]string {
	var out [][2]string
	for _, l := range languages {
		out = append(out, [2]string{l.Code, l.Name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

func (l *language) concerns(what, text string) bool {
	ts := tokens(text)
	for _, t := range l.about[what] {
		for i := range ts {
			if t.at(ts, i) {
				return true
			}
		}
	}
	return false
}

// instead offers wording that does the same job. It keeps the time, since that
// is what a reminder is for, and leaves the rest until the phone is unlocked.
func instead(m *message.Message, fs []Finding) string {
	l := languages[m.Language()]
	if l == nil {
		return ""
	}
	onlyName := true
	for _, f := range fs {
		onlyName = onlyName && f.Always
	}
	if onlyName {
		return "" // the words are fine, and the name is dealt with separately
	}
	all := strings.Join([]string{m.Title, m.Subtitle, m.Subject, m.Body, m.Preheader}, " ")
	say, when := "other", ""
	switch {
	case l.concerns("code", all):
		say = "code"
	case l.concerns("time", all):
		var vars []string
		for _, v := range message.Vars(all) {
			if whenName.MatchString(v.Name) && !strings.Contains(strings.Join(vars, " "), v.Raw) {
				vars = append(vars, v.Raw)
			}
		}
		say, when = "reminder", strings.Join(vars, ", ")
		if when != "" {
			say = "remind"
		}
	case l.concerns("money", all):
		say = "money"
	}
	return strings.NewReplacer("{open}", l.Open[string(m.Channel)], "{when}", when).Replace(l.Say[say])
}
