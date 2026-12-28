package message

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStringsFiles(t *testing.T) {
	dir := t.TempDir()
	android := write(t, dir, "res/values-fr-rCA/strings.xml", `<?xml version="1.0"?><resources>
	  <string name="ok_button">OK</string>
	  <!-- a note -->
	  <string name="notif_visit_title">Demain</string>
	  <string name="notif_visit_body">L\'heure : <b>%1$s</b> &amp; plus</string></resources>`)
	apple := write(t, dir, "en.lproj/Localizable.strings", `/* "push.old.body" = "gone"; */
	"push.visit.title" = "Visit \"one\"";
	// "push.x.body" = "gone too";
	"push.visit.body" = "At %@
soon";
	"sms_visit" = "Come in";`)
	catalog := write(t, dir, "L.xcstrings", `{"sourceLanguage":"en","version":"1.0","strings":{
	  "push_body":{"localizations":{"en":{"variations":{"plural":{"one":{"stringUnit":{"state":"x","value":"One visit"}},"other":{"stringUnit":{"value":"%d visits"}}}}},"de":{"stringUnit":{"value":"Besuch"}}}},
	  "Cancel":{}}}`)
	s, err := Load([]string{android, apple, catalog}, DefaultMatch)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range s.Messages {
		got = append(got, strings.Join([]string{string(m.Channel), m.Lang, m.ID, m.Title, m.Body}, "|"))
	}
	want := []string{
		"push|fr|notif_visit|Demain|L'heure : %1$s & plus",
		"push|en|push.visit|Visit \"one\"|At %@\nsoon",
		"sms|en|sms_visit||Come in",
		"push|de|push||Besuch",
		"push|en|push||{n, plural, =0 {%d visits} =1 {One visit}}",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
}

func TestEmail(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "welcome.eml", strings.ReplaceAll(`From: =?utf-8?q?Caf=C3=A9_Harbor?= <hello@example.com>
Subject: =?utf-8?b?VmlzaXQg4pyT?=
MIME-Version: 1.0
Content-Type: multipart/alternative; boundary=b

--b
Content-Type: text/plain

plain words
--b
Content-Type: text/html; charset=utf-8
Content-Transfer-Encoding: quoted-printable

<html><head><title>no</title><style>p{color:red}</style></head><body><div style=3D"display:none">Hidden pre=
header</div><p>Hi &amp; welcome</p></body></html>
--b--
`, "\n", "\r\n"))
	s, err := Load([]string{p}, DefaultMatch)
	if err != nil {
		t.Fatal(err)
	}
	m := s.Messages[0]
	if m.ID != "welcome" || m.From != "Café Harbor" || m.Subject != "Visit ✓" || m.Preheader != "Hidden preheader Hi & welcome" {
		t.Errorf("%+v", m)
	}
}

func TestVars(t *testing.T) {
	for in, want := range map[string]string{
		"{{ first_name | upcase }}": "first_name", "{{{raw}}}": "raw", "${user.name}": "user.name", "%{when}": "when", "#{when}": "when", "%(when)s": "when",
		"<%= Time %>": "time", "[[Slot]]": "slot", "{name}": "name", "{0}": "", "%@": "", "%2$s": "",
	} {
		v := Vars("a " + in + " b")
		if len(v) != 1 || v[0].Name != want || v[0].Raw != in {
			t.Errorf("%s: %+v", in, v)
		}
	}
	if v := Vars("50% off, up to 20% saved"); len(v) != 0 {
		t.Errorf("a percentage is not a placeholder: %+v", v)
	}
	if got := strings.Join(Branches("Hi {n, plural, one {a {x}} other {# b}}!"), "/"); got != "Hi a {x}!/Hi 3 b!" {
		t.Errorf("branches: %s", got)
	}
}

func TestMistakes(t *testing.T) {
	dir := t.TempDir()
	for text, want := range map[string]string{
		`{"messages":[{"id":"a","channel":"push","boddy":"x"}]}`:                                   "boddy",
		`{"messages":[{"channel":"push"}]}`:                                                        "no id",
		`{"messages":[{"id":"a","channel":"fax"}]}`:                                                "channel",
		`{"messages":[{"id":"a","channel":"sms"},{"id":"a","channel":"sms"}]}`:                     "two messages",
		`{"messages":[{"id":"a","channel":"push","subject":"x"}]}`:                                 "only an email",
		`{"files":["none/*.json"]}`:                                                                "nothing matches",
		`{"messages":[{"id":"a","channel":"sms"}],"allow":[{"id":"a","word":"clinic","why":" "}]}`: "reason",
	} {
		if _, err := Load([]string{write(t, dir, "f.json", text)}, DefaultMatch); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", text, err)
		}
	}
}
