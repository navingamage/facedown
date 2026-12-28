package message

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var yamlKey = regexp.MustCompile(`^("(?:[^"\\]|\\.)*"|'(?:[^']|'')*'|[^\s#'"\[\]{},&*!|>%@-][^#]*?|-[^\s#][^#]*?)\s*:(?:\s+(.*))?$`)

// flatYAML reads the part of YAML that translation files are written in: names
// inside names, lists, quotes and blocks of text. It is not a general reader,
// and says so when it meets something it cannot follow.
func flatYAML(raw []byte) ([]entry, error) {
	type level struct {
		indent int
		name   string
		item   bool // one of a list
		items  int  // how many it has had itself
	}
	var out []entry
	var stack []level
	path := func() string {
		var names []string
		for _, l := range stack {
			names = append(names, l.name)
		}
		return strings.Join(names, ".")
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	open := false // the last value may go on over more lines
	for i := 0; i < len(lines); i++ {
		text := strings.TrimRight(lines[i], " \t")
		body := strings.TrimLeft(text, " ")
		indent := len(text) - len(body)
		if body == "" || body[0] == '#' || body == "---" || body == "..." || body[0] == '%' {
			continue
		}
		if body[0] == '\t' {
			return nil, fmt.Errorf("line %d: YAML does not allow tabs at the start of a line", i+1)
		}
		item := body == "-" || strings.HasPrefix(body, "- ")
		m := yamlKey.FindStringSubmatch(body)
		if open && len(stack) > 0 && indent > stack[len(stack)-1].indent && m == nil && !item {
			out[len(out)-1].value += " " + strings.TrimSpace(uncomment(body))
			continue
		}
		open = false
		for len(stack) > 0 && (stack[len(stack)-1].indent > indent || stack[len(stack)-1].indent == indent && (!item || stack[len(stack)-1].item)) {
			stack = stack[:len(stack)-1]
		}
		line, value := i+1, ""
		switch {
		case item:
			if len(stack) == 0 {
				return nil, fmt.Errorf("line %d: a list at the top is not a translation file", i+1)
			}
			top := &stack[len(stack)-1]
			top.items++
			stack = append(stack, level{indent: indent, name: strconv.Itoa(top.items - 1), item: true})
			value = strings.TrimSpace(strings.TrimPrefix(body, "-"))
			if yamlKey.MatchString(value) && value[0] != '"' && value[0] != '\'' {
				// A list of records: carry on as if the first name had its own line.
				lines[i] = strings.Repeat(" ", indent+2) + value
				i--
				continue
			}
		case m != nil:
			name, err := scalar(m[1])
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", i+1, err)
			}
			stack = append(stack, level{indent: indent, name: name})
			value = strings.TrimSpace(m[2])
		default:
			return nil, fmt.Errorf("line %d: this YAML is more than facedown can follow", i+1)
		}
		if strings.HasPrefix(value, "&") || strings.HasPrefix(value, "!") { // a label or a type
			_, value, _ = strings.Cut(value, " ")
		}
		switch {
		case value == "" || value[0] == '#' || value[0] == '*':
			continue
		case value[0] == '|' || value[0] == '>':
			var block []string
			for i+1 < len(lines) {
				next := strings.TrimRight(lines[i+1], " \t")
				if next != "" && len(next)-len(strings.TrimLeft(next, " ")) <= indent {
					break
				}
				block = append(block, strings.TrimSpace(next))
				i++
			}
			out = append(out, entry{path(), strings.TrimSpace(strings.Join(block, "\n")), line})
			continue
		case value[0] == '"' || value[0] == '\'':
			for !closed(value) && i+1 < len(lines) { // a quoted value over several lines
				i++
				value += " " + strings.TrimSpace(lines[i])
			}
		default:
			open = true
		}
		s, err := scalar(value)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		out = append(out, entry{path(), s, line})
	}
	return out, nil
}

// closed reports whether a quoted value has reached its other quote.
func closed(s string) bool { return end(s) > 0 }

func end(s string) int {
	for i := 1; i < len(s); i++ {
		switch {
		case s[0] == '"' && s[i] == '\\':
			i++
		case s[0] == '\'' && s[i] == '\'' && i+1 < len(s) && s[i+1] == '\'':
			i++
		case s[i] == s[0]:
			return i
		}
	}
	return 0
}

func scalar(s string) (string, error) {
	if s == "" || s[0] != '"' && s[0] != '\'' {
		return strings.TrimSpace(uncomment(s)), nil
	}
	n := end(s)
	if n == 0 {
		return "", fmt.Errorf("a quote is never closed")
	}
	if s[0] == '\'' {
		return strings.ReplaceAll(s[1:n], "''", "'"), nil
	}
	return unicodeEscapes(s[1:n]), nil
}

func uncomment(s string) string {
	if i := strings.Index(s, " #"); i >= 0 {
		return s[:i]
	}
	return s
}
