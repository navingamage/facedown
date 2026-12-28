package message

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Folders that hold other people's code, or copies of this project's.
var ignored = []string{"node_modules", "vendor", "Pods", "Carthage", "build", "dist", "out", "target", "coverage", "DerivedData", "venv", "__pycache__"}

var (
	localeFolder = regexp.MustCompile(`(?i)^(locales?|i18n|l10n|langs?|languages?|translations?|messages)$`)
	javaMessages = regexp.MustCompile(`(?i)^(messages?|notifications?|i18n|strings|emails?|sms)([._-].*)?\.properties$`)
	valuesFolder = regexp.MustCompile(`^values(-.+)?$`)
)

// inFolder finds the files of a project that may hold messages.
func inFolder(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || slices.Contains(ignored, name)) {
				return filepath.SkipDir
			}
			return nil
		}
		parent := filepath.Base(filepath.Dir(path))
		inLocale := false
		if rel, err := filepath.Rel(root, path); err == nil {
			for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/") {
				inLocale = inLocale || localeFolder.MatchString(part)
			}
		}
		take := false
		switch strings.ToLower(filepath.Ext(name)) {
		case ".strings", ".xcstrings", ".arb", ".po", ".eml":
			take = true
		case ".xml":
			take = valuesFolder.MatchString(parent)
		case ".properties":
			take = javaMessages.MatchString(name)
		case ".json", ".yml", ".yaml":
			take = inLocale || name == "facedown.json"
		}
		if take {
			out = append(out, path)
		}
		return nil
	})
	return out, err
}

// expand finds what a pattern stands for. Two stars mean any number of folders.
func expand(pattern string) ([]string, error) {
	if !strings.Contains(pattern, "**") {
		return filepath.Glob(pattern)
	}
	slashed := filepath.ToSlash(pattern)
	root := slashed[:strings.Index(slashed, "**")]
	root = root[:strings.LastIndex(root, "/")+1]
	if root == "" {
		root = "."
	}
	quoted := regexp.QuoteMeta(slashed)
	quoted = strings.ReplaceAll(quoted, `\*\*/`, `(?:.*/)?`)
	quoted = strings.ReplaceAll(quoted, `\*\*`, `.*`)
	quoted = strings.ReplaceAll(quoted, `\*`, `[^/]*`)
	quoted = strings.ReplaceAll(quoted, `\?`, `[^/]`)
	re, err := regexp.Compile("^" + quoted + "$")
	if err != nil {
		return nil, err
	}
	var out []string
	if _, err := os.Stat(filepath.FromSlash(root)); err != nil {
		return nil, nil
	}
	err = filepath.WalkDir(filepath.FromSlash(root), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && slices.Contains(ignored, d.Name()) {
			return filepath.SkipDir
		}
		if !d.IsDir() && re.MatchString(filepath.ToSlash(path)) {
			out = append(out, path)
		}
		return nil
	})
	return out, err
}
