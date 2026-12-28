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
	if out := cli(t, 0, "demo"); !strings.Contains(out, "None of 5") {
		t.Error(out)
	}
	if out := cli(t, 0, "words"); !strings.Contains(out, "refuge") {
		t.Error(out)
	}
}
