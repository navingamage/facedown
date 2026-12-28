package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/navingamage/facedown/internal/demo"
)

// The tests that want GitHub's markers ask for them.
func init() { os.Unsetenv("GITHUB_ACTIONS") }

func cli(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, errw bytes.Buffer
	if code := run(args, &out, &errw); code != want {
		t.Fatalf("facedown %s: exit %d, want %d\n%s%s", strings.Join(args, " "), code, want, &out, &errw)
	}
	return out.String() + errw.String()
}

func files(t *testing.T) (careless, discreet string) {
	dir := t.TempDir()
	for _, n := range []string{"careless", "discreet"} {
		raw, err := demo.Files.ReadFile(n + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n+".json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "careless.json"), filepath.Join(dir, "discreet.json")
}

func TestCheck(t *testing.T) {
	careless, discreet := files(t)
	out := cli(t, 1, "check", careless)
	for _, want := range []string{"4 of 5 messages give something away", `"Refuge" in the app name`, `"HarborRefuge" in the sender name`,
		"shown even when previews are turned off", "say instead: Reminder: {{date}}, {{time}}.", "and 1 might"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	cli(t, 0, "check", discreet, "--strict")

	var rep struct {
		Messages []struct {
			ID       string
			Findings []struct{ Word, Level string }
		}
	}
	if err := json.Unmarshal([]byte(cli(t, 1, "check", "--json", careless)), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Messages) != 5 || len(rep.Messages[0].Findings) == 0 {
		t.Errorf("%+v", rep)
	}
}

func TestConfig(t *testing.T) {
	careless, _ := files(t)
	dir := filepath.Dir(careless)
	t.Chdir(dir)
	cli(t, 2, "check")
	if err := os.WriteFile("facedown.json", []byte(`{"files": ["disc*.json"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := cli(t, 0, "check"); !strings.Contains(out, "None of 5 messages") {
		t.Error(out)
	}
}

func TestPreview(t *testing.T) {
	careless, _ := files(t)
	page := filepath.Join(t.TempDir(), "p.html")
	cli(t, 0, "preview", careless, "-o", page)
	raw, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Harbor Women&#39;s Refuge", "Android", "Your HIV test results from Tuesday are ready…"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestOther(t *testing.T) {
	cli(t, 2, "chekc")
	cli(t, 2, "check", "nowhere.json")
	cli(t, 2, "check", "--match", "(", "x.json")
	if out := cli(t, 0, "demo"); !strings.Contains(out, "None of 5") || !strings.Contains(out, "  careless.json:4\n") {
		t.Error(out)
	}
	if out := cli(t, 0, "words"); !strings.Contains(out, "refuge") {
		t.Error(out)
	}
}

func TestBaseline(t *testing.T) {
	careless, _ := files(t)
	t.Chdir(t.TempDir())
	if out := cli(t, 0, "baseline", careless); !strings.Contains(out, "facedown.baseline.json: ") {
		t.Error(out)
	}
	if out := cli(t, 0, "check", careless, "--strict", "--baseline", "facedown.baseline.json"); !strings.Contains(out, "known from the baseline") {
		t.Error(out)
	}
	raw, _ := os.ReadFile(careless)
	changed := strings.Replace(strings.Replace(string(raw), "Your HIV test results", "Your results", 1), "New message", "Your debt", 1)
	if err := os.WriteFile(careless, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	out := cli(t, 1, "check", careless, "--baseline", "facedown.baseline.json")
	if !strings.Contains(out, `"debt" in the title`) || strings.Contains(out, "refuge\" in") || !strings.Contains(out, "put right") {
		t.Error(out)
	}
	cli(t, 2, "check", careless, "--baseline", "missing.json")
}

func TestTry(t *testing.T) {
	if out := cli(t, 1, "try", "Tu cita para la prueba de VIH es mañana", "--lang", "es", "--channel", "sms"); !strings.Contains(out, "say instead: Este es tu recordatorio.") {
		t.Error(out)
	}
	cli(t, 0, "try", "Your parcel is here")
	cli(t, 2, "try")
	cli(t, 2, "try", "x", "--channel", "fax")
	if out := cli(t, 0, "words", "--lang", "de"); !strings.Contains(out, "frauenhaus") {
		t.Error(out)
	}
	if out := cli(t, 2, "words", "--lang", "xx"); !strings.Contains(out, "es Spanish") {
		t.Error(out)
	}
}

func TestGitHub(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	summary := filepath.Join(dir, "summary.md")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	if err := os.MkdirAll("locales", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("locales/en.json", []byte("{\n\"push\": {\n\"title\": \"Hello\",\n\"body\": \"Your abortion | now\"}}"), 0o600); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(dir, "p.html")
	out := cli(t, 1, "check", ".", "--html", page)
	if !strings.Contains(out, "::error file=locales/en.json,line=4,title=Seen on a locked phone (push (en))::\"abortion\" in the body") {
		t.Error(out)
	}
	md, _ := os.ReadFile(summary)
	if !strings.Contains(string(md), "| ❌ | push (en) | abortion in the body |") {
		t.Errorf("%s", md)
	}
	if _, err := os.Stat(page); err != nil {
		t.Error(err)
	}
}
