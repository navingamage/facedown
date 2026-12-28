package message

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
)

func shape(ms []*Message) string {
	var out []string
	for _, m := range ms {
		out = append(out, strings.Join([]string{string(m.Channel), m.Lang, m.ID, m.Subject + m.Title, m.Body, fmt.Sprint(m.Line("body"))}, "|"))
	}
	return strings.Join(out, "\n")
}

func TestFormats(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"locales/es/app.json": {`{
  "button": {"ok": "Aceptar"},
  "notifications": {
    "visit": {
      "title": "Cita",
      "body": "Mañana a las {{time}}"
    }
  }
}`, "push|es|notifications.visit|Cita|Mañana a las {{time}}|6"},
		"i18n/de.json": {`{"push_visits_one": "Ein Besuch", "push_visits_other": "{{count}} Besuche"}`,
			"push|de|push_visits||{n, plural, =0 {Ein Besuch} =1 {{{count}} Besuche}}|1"},
		"lib/l10n/app_pt_BR.arb": {`{"@@locale": "pt_BR", "smsReminderBody": "Amanhã", "@smsReminderBody": {"description": "push"}, "ok": "OK"}`,
			"sms|pt|sms_Reminder||Amanhã|1"},
		"config/locales/mailers.yml": {`# a comment
en:
  user_mailer: # another
    welcome:
      subject: "Hello: \"you\""
      preheader: 'It''s time'
    long:
      subject: Plain words that
        carry on
  reminder:
    body: |
      First line

      second line
    list:
    - one
    - two
fr:
  sms:
    code: Votre code
  other: x
`, "email|en|user_mailer.welcome|Hello: \"you\"||5\nemail|en|user_mailer.long|Plain words that carry on||8\npush|en|reminder||First line\n\nsecond line|11\n" +
			"push|en|reminder.list.0||one|16\npush|en|reminder.list.1||two|17\nsms|fr|sms.code||Votre code|20"},
		"src/main/resources/messages_it.properties": {"# note\nok=Va bene\nreminder.title = L''appuntamento\nreminder.body: Domani \\\n   alle {0}\\u00e8\n",
			"push|it|reminder|L'appuntamento|Domani alle {0}è|4"},
		"locale/nl/LC_MESSAGES/django.po": {`msgid ""
msgstr ""
"Language: nl\n"

#: shop/cart.py:3
msgid "Cancel"
msgstr "Annuleren"

#: visits/notifications.py:10
msgid "Your visit is "
"tomorrow"
msgstr "Morgen "
"bezoek"

msgctxt "sms_late"
msgid "one"
msgid_plural "many"
msgstr[0] "een"
msgstr[1] "veel"
`, "push|nl|notif: Your visit is tomorrow||Morgen bezoek|12\nsms|nl|sms_late||{n, plural, =0 {een} =1 {veel}}|18"},
		"res/values-es/strings.xml": {"<resources>\n<plurals name=\"push_left\">\n<item quantity=\"one\">Una</item>\n<item quantity=\"other\">%d más</item></plurals>\n<string-array name=\"push_tips\"><item>A</item></string-array></resources>",
			"push|es|push_left||{n, plural, =0 {Una} =1 {%d más}}|3\npush|es|push_tips||A|5"},
		"plain.json": {`[
 {"id": "a", "channel": "sms",
  "body": "x"},
 {"id": "b", "channel": "sms", "body": "y"}]`, "sms||a||x|3\nsms||b||y|4"},
	} {
		s, err := Load([]string{write(t, t.TempDir(), name, c.text)}, DefaultMatch)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := shape(s.Messages); got != c.want {
			t.Errorf("%s gave\n%s\nwant\n%s", name, got, c.want)
		}
	}
}

func TestOldAppleStrings(t *testing.T) {
	var b strings.Builder
	b.WriteString("\xff\xfe")
	for _, u := range utf16.Encode([]rune(`"push_body" = "Déjà";`)) {
		b.WriteByte(byte(u))
		b.WriteByte(byte(u >> 8))
	}
	s, err := Load([]string{write(t, t.TempDir(), "fr.lproj/Localizable.strings", b.String())}, DefaultMatch)
	if err != nil || shape(s.Messages) != "push|fr|push||Déjà|1" {
		t.Errorf("%v %v", s, err)
	}
}

func TestFolders(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "locales/en/a.json", `{"push": {"body": "one"}}`)
	write(t, dir, "locales/broken.yml", "a:\n\t- b")
	write(t, dir, "node_modules/x/locales/en.json", `{"push": {"body": "not ours"}}`)
	write(t, dir, "package.json", `{"push": "not a message"}`)
	write(t, dir, "deep/er/app/res/values/strings.xml", `<resources><string name="push_body">two</string></resources>`)
	s, err := Load([]string{dir}, DefaultMatch)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Messages) != 2 || len(s.Skipped) != 1 || !strings.Contains(s.Skipped[0], "line 2") {
		t.Errorf("%s\n%q", shape(s.Messages), s.Skipped)
	}
	conf := write(t, dir, "facedown.json", `{"files": ["**/values*/strings.xml", "locales/**/*.json"]}`)
	if s, err = Load([]string{conf}, DefaultMatch); err != nil || len(s.Messages) != 2 {
		t.Errorf("two stars: %v %v", s, err)
	}
}

func TestLanguages(t *testing.T) {
	for path, want := range map[string]string{
		"x/values-fr-rCA/strings.xml": "fr", "x/pt-BR.lproj/L.strings": "pt", "x/en.json": "en", "x/app_zh_Hant.arb": "zh", "x/messages.es-419.yml": "es",
		"x/values/strings.xml": "", "x/values-night/strings.xml": "", "x/values-sw600dp/strings.xml": "", "x/Base.lproj/L.strings": "", "x/app.json": "", "x/de/app.json": "de",
	} {
		if got := pathLang(path); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}
