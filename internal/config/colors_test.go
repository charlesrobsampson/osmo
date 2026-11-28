package config

import (
	"strings"
	"testing"
)

func TestDefaultColors(t *testing.T) {
	want := []Role{
		{"word", -1}, {"pivot", 1}, {"guide", 244}, {"context", 244}, {"status", 244},
		{"title", 244}, {"keyword", 5}, {"string", 2}, {"number", 6}, {"comment", 244}, {"frame", 244},
		{"tree_numbers", 244}, {"tree_number_current", 1}, {"decision", 3}, {"guess", 6},
	}
	got := Default().Colors.Roles()
	if len(got) != len(want) {
		t.Fatalf("roles %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("role %d is %v, want %v", i, got[i], want[i])
		}
	}
}

func TestRolesFollowTheFile(t *testing.T) {
	cfg, err := Parse([]byte(`{"colors": {"pivot": 33, "word": 250}}`))
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]int{}
	for _, r := range cfg.Colors.Roles() {
		roles[r.Name] = r.Number
	}
	if roles["pivot"] != 33 || roles["word"] != 250 || roles["guide"] != 244 {
		t.Errorf("roles %v", roles)
	}
}

func TestTemplateHasColors(t *testing.T) {
	text := Template()
	for _, want := range []string{`"colors": {`, `"pivot": 1,`, `"word": -1`, `"tree_numbers": 244,`, `"tree_number_current": 1`} {
		if !strings.Contains(text, want) {
			t.Errorf("template lacks %s", want)
		}
	}
	if strings.Index(text, `"colors"`) < strings.Index(text, `"blocks"`) {
		t.Error("colors should come after blocks")
	}
}
