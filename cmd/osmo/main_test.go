package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/tui"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    options
		wantErr string
	}{
		{name: "no args", args: nil},
		{name: "path", args: []string{"file.txt"}, want: options{path: "file.txt"}},
		{name: "resume", args: []string{"-c"}, want: options{resume: true}},
		{name: "follow with path", args: []string{"--follow", "file.txt"}, want: options{follow: true, path: "file.txt"}},
		{name: "follow without path", args: []string{"--follow"}, want: options{follow: true}},
		{name: "single dash follow", args: []string{"-follow"}, want: options{follow: true}},
		{name: "version", args: []string{"--version"}, want: options{version: true}},
		{name: "no config", args: []string{"--no-config", "file.txt"}, want: options{noConfig: true, path: "file.txt"}},
		{name: "long ticker", args: []string{"--long", "ticker"}, want: options{long: tui.LongTicker, longSet: true}},
		{name: "long split", args: []string{"--long", "split", "file.txt"}, want: options{long: tui.LongSplit, longSet: true, path: "file.txt"}},
		{name: "long whole", args: []string{"-long=whole"}, want: options{long: tui.LongWhole, longSet: true}},
		{name: "long unknown", args: []string{"--long", "cut"}, wantErr: "ticker, split, whole"},
		{name: "unknown flag", args: []string{"--bogus"}, wantErr: "bogus"},
		{name: "path then -c", args: []string{"file.txt", "-c"}, wantErr: "before the path"},
		{name: "-c then path", args: []string{"-c", "file.txt"}, wantErr: "cannot be combined with a path"},
		{name: "two paths", args: []string{"a", "b"}, wantErr: "too many"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			got, err := parseArgs(tt.args, &stderr)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("want error containing %q, got none", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %q does not contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantCode  int
		wantOut   string // substring of stdout
		wantErr   string // substring of stderr
		wantNoOut bool
		wantNoErr bool
	}{
		{name: "version", args: []string{"--version"}, wantCode: 0, wantOut: "osmo " + version + "\n", wantNoErr: true},
		{name: "help", args: []string{"--help"}, wantCode: 0, wantOut: "usage: osmo", wantNoErr: true},
		{name: "short help", args: []string{"-h"}, wantCode: 0, wantOut: "usage: osmo", wantNoErr: true},
		{name: "unknown flag", args: []string{"--bogus"}, wantCode: 2, wantErr: "usage: osmo", wantNoOut: true},
		{name: "path and -c", args: []string{"-c", "file.txt"}, wantCode: 2, wantErr: "usage: osmo", wantNoOut: true},
		{name: "path then -c", args: []string{"file.txt", "-c"}, wantCode: 2, wantErr: "usage: osmo", wantNoOut: true},
		{name: "two paths", args: []string{"a", "b"}, wantCode: 2, wantErr: "usage: osmo", wantNoOut: true},
		{name: "no args does nothing", args: nil, wantCode: 0, wantNoOut: true, wantNoErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runWith(tt.args, &stdout, &stderr, newFakeEnv(nil, true).env)
			if code != tt.wantCode {
				t.Fatalf("exit code %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}
			if tt.wantOut != "" && !strings.Contains(stdout.String(), tt.wantOut) {
				t.Errorf("stdout %q does not contain %q", stdout.String(), tt.wantOut)
			}
			if tt.wantErr != "" && !strings.Contains(stderr.String(), tt.wantErr) {
				t.Errorf("stderr %q does not contain %q", stderr.String(), tt.wantErr)
			}
			if tt.wantNoOut && stdout.Len() != 0 {
				t.Errorf("unexpected stdout %q", stdout.String())
			}
			if tt.wantNoErr && stderr.Len() != 0 {
				t.Errorf("unexpected stderr %q", stderr.String())
			}
		})
	}
}
