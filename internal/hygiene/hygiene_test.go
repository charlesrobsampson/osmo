package hygiene

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The patterns are assembled from pieces so this file does not match itself.
var shapes = []struct {
	name string
	re   *regexp.Regexp
}{
	{"macOS home path", regexp.MustCompile(`(?:^|[\s"'` + "`" + `=(:])(/Us` + `ers/[^/\s"'` + "`" + `]+/?)`)},
	{"Linux home path", regexp.MustCompile(`(?:^|[\s"'` + "`" + `=(:])(/ho` + `me/[^/\s"'` + "`" + `]+/?)`)},
	{"Windows home path", regexp.MustCompile(`([A-Za-z]:\\Us` + `ers\\)`)},
	{"email address", regexp.MustCompile(`([A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,})`)},
	{"token", regexp.MustCompile(`(sk-an` + `t-|ghp` + `_|AK` + `IA[0-9A-Z]{8})`)},
	{"old example name", regexp.MustCompile(`(?i)(ch` + `arley)`)},
	{"plan folder", regexp.MustCompile(`(-pl` + `an/)`)},
}

// allowed lists the synthetic values a file may contain, by file.
var allowed = map[string][]string{
	"internal/config/load_test.go": {"/Us" + "ers/u", "/ho" + "me/u"},
}

func violations(name string, content []byte, denied []string) []string {
	if bytes.IndexByte(content, 0) >= 0 {
		return nil
	}
	var found []string
	text := string(content)
	for _, s := range shapes {
	match:
		for _, sub := range s.re.FindAllStringSubmatch(text, -1) {
			m := sub[1]
			for _, ok := range allowed[name] {
				if strings.TrimSuffix(m, "/") == ok {
					continue match
				}
			}
			if s.name == "email address" && strings.HasPrefix(m, "noreply@") ||
				s.name == "email address" && strings.Contains(m, "+noreply@") {
				continue
			}
			found = append(found, name+": "+s.name)
		}
	}
	lower := strings.ToLower(text)
	for _, term := range denied {
		if strings.Contains(lower, term) {
			found = append(found, name+": listed term")
		}
	}
	return found
}

func readDenyList(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open deny list: %v", err)
	}
	defer f.Close()
	var terms []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			terms = append(terms, strings.ToLower(line))
		}
	}
	return terms
}

func TestViolations(t *testing.T) {
	home := "/Us" + "ers/"
	tests := []struct {
		name    string
		file    string
		content string
		denied  []string
		want    int
	}{
		{"clean", "a.go", "package a\n", nil, 0},
		{"macOS home", "a.go", "p := \"" + home + "sam/notes\"", nil, 1},
		{"linux home", "a.go", "p := \"/ho" + "me/sam/x\"", nil, 1},
		{"windows home", "a.go", `C:\Us` + `ers\sam`, nil, 1},
		{"synthetic path in the config test", "internal/config/load_test.go", "\"" + home + "u/.config\" \"/ho" + "me/u\"", nil, 0},
		{"synthetic path elsewhere", "b.go", "\"" + home + "u/.config\"", nil, 1},
		{"email", "a.md", "write to sam" + "@example.org", nil, 1},
		{"noreply email", "a.md", "noreply" + "@example.org", nil, 0},
		{"token", "a.txt", "key sk-an" + "t-abc", nil, 1},
		{"aws key", "a.txt", "AK" + "IAABCDEFGH", nil, 1},
		{"old example name, any case", "a.md", "from: Ch" + "arley", nil, 1},
		{"neutral example name", "a.md", "from: alex", nil, 0},
		{"plan folder", "a.md", "see osmo-pl" + "an/x", nil, 1},
		{"listed term, any case", "a.md", "The Acme Portal", []string{"acme portal"}, 1},
		{"no list, no term", "a.md", "The Acme Portal", nil, 0},
		{"binary skipped", "a.png", "\x00" + home + "sam/", nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := violations(tt.file, []byte(tt.content), tt.denied); len(got) != tt.want {
				t.Errorf("violations = %v, want %d", got, tt.want)
			}
		})
	}
}

func TestDenyListFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deny.txt")
	if err := os.WriteFile(path, []byte("# private names\n\nAcme Portal\n  other-thing  \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readDenyList(t, path)
	if len(got) != 2 || got[0] != "acme portal" || got[1] != "other-thing" {
		t.Errorf("terms = %q", got)
	}
}

func repoFiles(t *testing.T, root string) []string {
	t.Helper()
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	if out, err := cmd.Output(); err == nil {
		var files []string
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
		return files
	}
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return files
}

func TestRepositoryStaysPublicSafe(t *testing.T) {
	root := filepath.Join("..", "..")
	var denied []string
	if path := os.Getenv("OSMO_DENYLIST"); path != "" {
		denied = readDenyList(t, path)
	}
	for _, name := range repoFiles(t, root) {
		content, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue // listed but deleted in the working tree
		}
		for _, v := range violations(name, content, denied) {
			t.Error(v)
		}
	}
}

func TestLicenceAndReadme(t *testing.T) {
	root := filepath.Join("..", "..")
	licence, err := os.ReadFile(filepath.Join(root, "LICENSE"))
	if err != nil {
		t.Fatalf("read LICENSE: %v", err)
	}
	for _, want := range []string{"MIT License", "Copyright (c) 2026 charlesrobsampson", "Permission is hereby granted, free of charge"} {
		if !strings.Contains(string(licence), want) {
			t.Errorf("LICENSE lacks %q", want)
		}
	}
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(strings.TrimSpace(string(readme)), "License: MIT") {
		t.Error("README does not end with `License: MIT`")
	}
	if !strings.Contains(string(readme), "go install github.com/charlesrobsampson/osmo/cmd/osmo@latest") {
		t.Error("README lacks the go install line")
	}
}

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReadmeStandsAlone(t *testing.T) {
	readme := readRepoFile(t, "README.md")
	tests := []struct{ name, want string }{
		{"what it is", "A terminal reader that shows text one word at a time"},
		{"install", "\n## Install\n"},
		{"usage", "\n## Usage\n"},
		{"keys", "\n## Changing keys\n"},
		{"config", "\n## Config file\n"},
		{"conversation format link", "docs/conversation-format.md"},
		{"plain text note", "\n## Plain text and Termux\n"},
		{"docs index", "\n## More documentation\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(readme, tt.want) {
				t.Errorf("README lacks %q", tt.want)
			}
		})
	}
	if strings.Contains(readme, "Status: work in progress") {
		t.Error("README still says it is a work in progress")
	}
}

func TestDocLinksResolve(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)\s]+)\)|` + "`" + `(docs/[A-Za-z0-9_-]+\.md)` + "`")
	pages, err := filepath.Glob(filepath.Join("..", "..", "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	pages = append(pages, filepath.Join("..", "..", "README.md"))
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range link.FindAllStringSubmatch(string(data), -1) {
			target, base := m[1], filepath.Dir(page)
			if target == "" {
				target, base = m[2], filepath.Join("..", "..")
			}
			if strings.Contains(target, "://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			target, _, _ = strings.Cut(target, "#")
			if _, err := os.Stat(filepath.Join(base, target)); err != nil {
				t.Errorf("%s links %s, which does not exist", filepath.Base(page), target)
			}
		}
	}
}

func TestReadmeUsageMatchesHelp(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "osmo")
	if out, err := exec.Command("go", "build", "-o", binary, "../../cmd/osmo").CombinedOutput(); err != nil {
		t.Fatalf("build osmo: %v\n%s", err, out)
	}
	help, err := exec.Command(binary, "--help").CombinedOutput()
	if err != nil {
		t.Fatalf("osmo --help: %v\n%s", err, help)
	}
	readme := readRepoFile(t, "README.md")
	_, afterUsage, ok := strings.Cut(readme, "\n## Usage\n")
	if !ok {
		t.Fatal("README has no Usage section")
	}
	_, block, _ := strings.Cut(afterUsage, "```\n")
	block, _, _ = strings.Cut(block, "```")

	flagNames := regexp.MustCompile(`--?[a-zA-Z][a-zA-Z-]*`)
	flagsOf := func(text string) map[string]bool {
		set := map[string]bool{}
		for _, line := range strings.Split(text, "\n") {
			if !strings.HasPrefix(line, "  -") {
				continue
			}
			// the description after the first double space is prose, not flags
			names, _, _ := strings.Cut(strings.TrimSpace(line), "  ")
			for _, name := range flagNames.FindAllString(names, -1) {
				set[name] = true
			}
		}
		return set
	}
	_, topFlags, _ := strings.Cut(string(help), "\nflags:\n")
	topFlags, _, _ = strings.Cut(topFlags, "\n\n")
	helpFlags, usageFlags := flagsOf(topFlags), flagsOf(block)
	for name := range helpFlags {
		if !usageFlags[name] {
			t.Errorf("--help lists %s, which the README Usage block does not", name)
		}
	}
	for name := range usageFlags {
		if !helpFlags[name] {
			t.Errorf("the README Usage block lists %s, which --help does not", name)
		}
	}
	if len(helpFlags) == 0 {
		t.Error("found no flags in --help")
	}
}
