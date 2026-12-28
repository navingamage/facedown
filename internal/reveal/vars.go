package reveal

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/navingamage/facedown/internal/message"
)

var whenName = regexp.MustCompile(`time|date|day|when|hour`)

// kind is what a placeholder probably holds, going by its name.
type kind struct {
	name   *regexp.Regexp
	sample string
	topic  string
	learns string
	level  Level
	note   string
}

const giveSamples = "list its real values under samples, so they can be checked"

// The order matters: clinic_name is a clinic before it is a name.
var kinds = []kind{
	{regexp.MustCompile(`diagnos|condition|medication|medicine|drug|prescri|symptom|treatment|allerg|test_?(name|type|result)|result|procedure|specialt`), "Metformin", "health", "something about their health", Tells, ""},
	{regexp.MustCompile(`appointment_?type|visit_?type|reason|service|program|department|category|topic|case_?type|offence|charge`), "Follow-up", "unknown", "why they are being contacted", Hints, giveSamples},
	{regexp.MustCompile(`clinic|hospital|organi[sz]ation|(^|[._])org|company|agency|shelter|centre|center|practice|business|merchant|branch|site_?name`), "Northside Centre", "unknown", "who is contacting them", Hints, giveSamples},
	{regexp.MustCompile(`address|location|venue|place|street|(^|[._])room`), "Room 4", "place", "where they are going", Hints, giveSamples},
	{regexp.MustCompile(`doctor|provider|therapist|counsel|clinician|physician|nurse|advocate|attorney|lawyer|case_?worker|agent|staff`), "Sam Okafor", "unknown", "who they are seeing", Hints, "a name can be looked up"},
	{regexp.MustCompile(`sender|author|from_?(name|user)`), "Sam Okafor", "unknown", "who is writing to them", Hints, ""},
	{regexp.MustCompile(`message|(^|[._])(body|text|content|note|notes|comment|preview|snippet|subject|title|description|details)$`), "Are you still coming on Tuesday?", "unknown", "whatever somebody wrote", Tells, "nobody can check this before it is sent"},
	{regexp.MustCompile(`code|otp|(^|[._])pin$|token`), "481 920", "", "", "", ""},
	{regexp.MustCompile(`amount|balance|total|price|(^|[._])due$|fee`), "$240.00", "", "", "", ""},
	{regexp.MustCompile(`time|hour`), "2:30", "", "", "", ""},
	{regexp.MustCompile(`date|day|when`), "Tuesday", "", "", "", ""},
	{regexp.MustCompile(`url|link|href`), "exmpl.co/x7Kq", "", "", "", ""},
	{regexp.MustCompile(`count|number|qty|(^|[._])n$|num`), "3", "", "", "", ""},
	{regexp.MustCompile(`name|user|customer|client|patient|member|recipient`), "Rosa", "", "", "", ""},
}

func kindOf(name string) *kind {
	for i := range kinds {
		if name != "" && kinds[i].name.MatchString(name) {
			return &kinds[i]
		}
	}
	return nil
}

// supplied returns the real values the user gave for a placeholder. One with no
// name goes by its message and its place: visit.1, or visit.title.1 when the
// title and the body each have a first one.
func supplied(m *message.Message, where string, v message.Var, samples map[string][]string) []string {
	if v.Name != "" {
		return samples[v.Name]
	}
	id := strings.ToLower(m.ID)
	if s := samples[id+"."+where+"."+v.Pos]; len(s) > 0 {
		return s
	}
	return samples[id+"."+v.Pos]
}

func sample(v message.Var, s []string, variant int) string {
	if len(s) > 0 {
		return s[variant%len(s)]
	}
	if k := kindOf(v.Name); k != nil {
		return k.sample
	}
	if strings.HasPrefix(v.Raw, "%") && strings.HasSuffix(v.Raw, "d") {
		return "3"
	}
	return "···"
}

// unknowns are placeholders whose contents matter and were not supplied.
func unknowns(m *message.Message, samples map[string][]string) []Finding {
	var out []Finding
	for _, t := range texts(m) {
		for _, b := range message.Branches(t[1]) {
			for _, v := range message.Vars(b) {
				if len(supplied(m, t[0], v, samples)) > 0 {
					continue
				}
				f := Finding{Where: t[0], Word: v.Raw, Always: t[0] == "sender name" || t[0] == "app name"}
				if v.Name == "" {
					if strings.HasSuffix(v.Raw, "d") {
						continue
					}
					f.Topic, f.Learns, f.Level, f.Nameless = "unknown", "whatever goes here, which its name does not say", Hints, true
					f.Note = fmt.Sprintf("list its real values under samples, as %q", m.ID+"."+v.Pos)
				} else if k := kindOf(v.Name); k != nil && k.topic != "" {
					f.Topic, f.Learns, f.Level, f.Note = k.topic, k.learns, k.level, k.note
				} else {
					continue
				}
				out = append(out, f)
			}
		}
	}
	return out
}
