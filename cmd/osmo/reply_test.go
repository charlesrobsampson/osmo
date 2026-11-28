package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRoleFlag(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    string
		errText string
	}{
		{"with follow", []string{"--follow", "--role", "charles", "thread.md"}, "charles", ""},
		{"not given", []string{"--follow", "thread.md"}, "", ""},
		{"without follow", []string{"--role", "charles", "thread.md"}, "", "--follow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, err := parseArgs(tt.args, new(bytes.Buffer))
			if tt.errText != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errText) {
					t.Fatalf("error %v, want %q", err, tt.errText)
				}
				return
			}
			if err != nil || opts.role != tt.want {
				t.Fatalf("role %q, err %v; want %q", opts.role, err, tt.want)
			}
		})
	}
	var out bytes.Buffer
	usage(&out)
	if !strings.Contains(out.String(), "--role") {
		t.Error("usage does not list --role")
	}
}
