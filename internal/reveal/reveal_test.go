package reveal

import (
	"strings"
	"testing"

	"github.com/navingamage/facedown/internal/message"
)

func one(t *testing.T, s *message.Set) *Result {
	t.Helper()
	r, err := Check(s)
	if err != nil {
		t.Fatal(err)
	}
	return r.Results[0]
}

func sms(from, body string) *message.Set {
	return &message.Set{Messages: []*message.Message{{ID: "m", Channel: message.SMS, From: from, Body: body}}}
}

func TestGivesAway(t *testing.T) {
	for body, want := range map[string]string{
		"Your appointment at Women's Shelter is on Monday":         "abuse",
		"Your appointment at the WOMEN’S SHELTER is on Monday":     "abuse",
		"Time to take your PrEP":                                   "health",
		"Your pregnancy scan is on 4 May":                          "health",
		"See https://harborrefuge.org/v/81 for the details":        "abuse",
		"Details: planned-parenthood-abortion.example.com":         "health",
		"Court date: 9am Tuesday":                                  "law",
		"Your account is past due":                                 "money",
		"Well done, 30 days sober!":                                "recovery",
		"Your asylum interview has moved":                          "immigration",
		"Alex matched with you":                                    "dating",
		"{count, plural, one {A visit} other {# abortion visits}}": "health",
	} {
		r := one(t, sms("Us", body))
		if r.Worst() != Tells || r.Findings[0].Topic != want {
			t.Errorf("%q: %+v", body, r.Findings)
		}
	}
	for name, ok := range map[string]bool{"HarborRefuge": false, "METHADONECL": false, "Refuge": false, "Harbor": true, "NHSNoReply": true, "Grapevine": true} {
		r := one(t, sms(name, "Reminder"))
		if (len(r.Findings) == 0) != ok {
			t.Errorf("sender %s: %+v", name, r.Findings)
		}
		if !ok && !r.Findings[0].Always {
			t.Errorf("sender %s should be marked as always shown", name)
		}
	}
}

// People stop reading a tool that cries wolf.
func TestOrdinaryMessages(t *testing.T) {
	for _, body := range []string{
		"Your parcel arrives today between 2 and 4",
		"Prepare for take-off: gate 14 closes at 9:10",
		"Dinner at eight? Reply YES to confirm your table",
		"Your ride is here. Look for a blue Toyota",
		"Transfer complete. Transport resumes at noon",
		"New episode: The Great Cake Contest",
		"Your warranty has been extended for a year",
		"Sam commented on your photo",
		"The library book you reserved is ready to collect",
		"Storm warning: high winds from 6pm",
		"Rosa, your table for four is booked for {{date}} at {{time}}",
		"Your subscription renews tomorrow",
		"Standard delivery is running a day late",
		"Constitution quiz: play today's round",
		"Your bike has been repaired and is ready",
	} {
		if r := one(t, sms("Shop", body)); len(r.Findings) > 0 {
			t.Errorf("%q: %+v", body, r.Findings)
		}
	}
}

func TestHints(t *testing.T) {
	for body, topic := range map[string]string{
		"481 920 is your sign-in code":  "code",
		"Your PIN is 4821":              "code",
		"You sent $1,240.00 to Sam":     "money",
		"See you at 41 West Elm Street": "place",
		"Message from your doctor":      "health",
		"{{clinic_name}} confirmed":     "unknown",
		"%1$s confirmed":                "unknown",
	} {
		r := one(t, sms("Us", body))
		if r.Worst() != Hints || r.Findings[0].Topic != topic {
			t.Errorf("%q: %+v", body, r.Findings)
		}
	}
	if r := one(t, sms("Us", "You have %d new messages")); len(r.Findings) != 0 {
		t.Errorf("a plain number is harmless: %+v", r.Findings)
	}
	for _, body := range []string{"{{diagnosis}} update", "Sam: {{message}}", "Take {{medication_name}} now", "<%= note %>"} {
		if r := one(t, sms("Us", body)); r.Worst() != Tells {
			t.Errorf("%q should fail: %+v", body, r.Findings)
		}
	}
}

func TestSamples(t *testing.T) {
	s := sms("Us", "Reminder from {{clinic_name}}, {{date}}")
	s.Samples = map[string][]string{"clinic_name": {"Northside", "Elm Lodge", "Elm Fertility Centre"}, "date": {"Tuesday", "Friday"}}
	r := one(t, s)
	if len(r.Findings) != 1 || r.Findings[0].Word != "Fertility" || r.Findings[0].Level != Tells {
		t.Errorf("%+v", r.Findings)
	}
}

func TestNamelessPlaceholders(t *testing.T) {
	s := sms("Us", "%1$s is due by %2$s")
	r := one(t, s)
	if len(r.Findings) != 2 || !r.OnlyNameless() || r.Instead != "" || !strings.Contains(r.Findings[1].Note, `"m.2"`) {
		t.Errorf("%+v %q", r.Findings, r.Instead)
	}
	s.Samples = map[string][]string{"m.1": {"Passport", "Asylum form"}, "m.body.2": {"Friday"}}
	if r = one(t, s); len(r.Findings) != 1 || r.Findings[0].Word != "Asylum" {
		t.Errorf("%+v", r.Findings)
	}
	s = sms("Us", "%@ and %@")
	s.Samples = map[string][]string{"m.2": {"your rehab"}}
	if r = one(t, s); len(r.Findings) != 2 || r.Worst() != Tells {
		t.Errorf("counted from the first: %+v", r.Findings)
	}
}

func TestOwnWordsAndAllow(t *testing.T) {
	s := sms("Us", "Kaleidoscope venter i morgen, debt")
	s.Messages[0].Lang = "da"
	s.Words = map[string][]string{"identity": {"kaleidoscope"}}
	r, err := Check(s)
	if err != nil {
		t.Fatal(err)
	}
	if fs := r.Results[0].Findings; len(fs) != 1 || fs[0].Topic != "identity" || r.Foreign != 1 {
		t.Errorf("%+v", fs)
	}
	s.Allow = []message.Allow{{ID: "m", Word: "kaleidoscope", Why: "x"}, {ID: "gone", Word: "y", Why: "x"}}
	r, _ = Check(s)
	if r.Failed(true) || len(r.Unused) != 1 || len(r.Results[0].Allowed) != 1 {
		t.Errorf("%+v", r)
	}
	s.Words = map[string][]string{"healht": {"x"}}
	if _, err := Check(s); err == nil || !strings.Contains(err.Error(), "health") {
		t.Errorf("a misspelt topic: %v", err)
	}
}

func TestCutOff(t *testing.T) {
	pad := strings.Repeat("word ", 40)
	r := one(t, sms("Us", pad+"about your abortion"))
	if r.Worst() != Hints || !strings.Contains(r.Findings[0].Note, "cut off") {
		t.Errorf("past the end: %+v", r.Findings)
	}
	r = one(t, sms("Us", pad[:60]+"about your abortion"))
	if r.Worst() != Tells || !strings.Contains(r.Findings[0].Note, "Android") {
		t.Errorf("iPhone only: %+v", r.Findings)
	}
}

// Advice that fails its own check would be worse than none.
func TestSuggestionsPass(t *testing.T) {
	for _, ch := range []message.Channel{message.Push, message.SMS, message.Email} {
		for _, body := range []string{
			"Your HIV clinic appointment is {{date}} at {{ time }}", "Your pregnancy scan is tomorrow", "Your rent payment is overdue",
			"Your rehab sign-in code is 4821", "Your biopsy came back",
		} {
			m := &message.Message{ID: "m", Channel: ch, From: "Us", Body: body}
			r := one(t, &message.Set{Messages: []*message.Message{m}})
			if r.Instead == "" {
				t.Errorf("no suggestion for %q", body)
			}
			again := *m
			again.Body = r.Instead
			if x := one(t, &message.Set{Messages: []*message.Message{&again}}); len(x.Findings) > 0 {
				t.Errorf("the suggestion %q was itself flagged: %+v", r.Instead, x.Findings)
			}
		}
	}
}

func TestWordLists(t *testing.T) {
	seen := map[string]string{}
	for _, topic := range Topics("en") {
		if topic.Learns == "" {
			t.Errorf("%s has no explanation", topic.Key)
		}
		for _, w := range append(append([]string{}, topic.Tells...), topic.Hints...) {
			if seen[w] != "" {
				t.Errorf("%q is in both %s and %s", w, seen[w], topic.Key)
			}
			seen[w] = topic.Key
		}
	}
}
