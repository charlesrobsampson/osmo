package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestOpensJSON(t *testing.T) {
	const config = "// the build\n{\n  \"name\": \"osmo\",\n  \"steps\": [{\"id\": \"fmt\"}]\n}\n"
	tests := []struct {
		name, file, text string
		wantView         []string
		wantNot          []string
	}{
		{"json file reads as a tree", "a.json", config, []string{"the"}, []string{"{"}},
		{"jsonc file", "a.jsonc", config, []string{"the"}, []string{"{"}},
		{"no extension", "config", "{\"name\": \"osmo\"}", []string{"name"}, []string{"{"}},
		{"text file with json stays text", "a.txt", "{\"name\": \"osmo\"}", []string{"{\"name\":"}, nil},
		{"invalid json says so", "a.json", "{\n\"a\" 1}", []string{"not valid JSON, reading as text (line 2)"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, true)
			var out, errb bytes.Buffer
			if code := runWith([]string{write(t, tt.file, tt.text)}, &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			v := viewOf(t, f.started)
			for _, want := range tt.wantView {
				if !strings.Contains(v, want) {
					t.Errorf("view lacks %q:\n%s", want, v)
				}
			}
			for _, not := range tt.wantNot {
				if strings.Contains(v, not) {
					t.Errorf("view has %q:\n%s", not, v)
				}
			}
		})
	}
}

func TestPipedJSONIsATree(t *testing.T) {
	f := stdinEnv("{\"title\": \"osmo\"}")
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if v := viewOf(t, f.started); strings.Contains(v, "{") || !strings.Contains(v, "title") {
		t.Errorf("piped JSON did not read as a tree:\n%s", v)
	}
}
