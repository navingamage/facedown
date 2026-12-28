package message

import (
	"os/exec"
	"strings"
	"testing"
)

const awkward = `---
"quoted key": 'single ''quoted'''
plain: value: with colons and # no comment
url: http://example.com/a#b # a comment
folded: >-
  one
  two

  three
people:
  - name: Ann
    role: "a \"b\""
  - name: Bo
empty:
nested:
    deep:
        er: x
"multi": "over
  two lines"
back: end
`

func TestYAML(t *testing.T) {
	es, err := flatYAML([]byte(awkward))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range es {
		got = append(got, e.key+"="+e.value)
	}
	want := "quoted key=single 'quoted'|plain=value: with colons and|url=http://example.com/a#b|folded=one\ntwo\n\nthree|people.0.name=Ann|people.0.role=a \"b\"|people.1.name=Bo|nested.deep.er=x|multi=over two lines|back=end"
	if strings.Join(got, "|") != want {
		t.Errorf("got  %q\nwant %q", strings.Join(got, "|"), want)
	}
	for _, bad := range []string{"a:\n\tb: c", "- x", "{a: b}", "a: \"never closed"} {
		if es, err := flatYAML([]byte(bad)); err == nil {
			t.Errorf("%q was read as %v", bad, es)
		}
	}
}

// Where Ruby is installed its own reader checks the names and the structure.
func TestYAMLAgainstRuby(t *testing.T) {
	ruby, err := exec.LookPath("ruby")
	if err != nil {
		t.Skip("no Ruby here")
	}
	src := strings.Replace(awkward, "plain: value: with colons and # no comment\n", "", 1) // Ruby refuses this one
	cmd := exec.Command(ruby, "-ryaml", "-e", `
def walk(x, n)
  case x
  when Hash then x.each { |k, v| walk(v, n + [k]) }
  when Array then x.each_with_index { |v, i| walk(v, n + [i]) }
  when nil
  else puts "#{n.join(".")}=#{x.split.join(" ")}"
  end
end
walk(YAML.load(STDIN.read), [])`)
	cmd.Stdin = strings.NewReader(src)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	es, err := flatYAML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, e := range es {
		got.WriteString(e.key + "=" + strings.Join(strings.Fields(e.value), " ") + "\n")
	}
	if got.String() != strings.ReplaceAll(string(out), "\r\n", "\n") {
		t.Errorf("facedown read\n%s\nand Ruby\n%s", got.String(), out)
	}
}
