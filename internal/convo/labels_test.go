package convo

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// memorySink is a file that exists only once opened.
type memorySink struct {
	opened    int
	failOpen  error
	failWrite error
	data      bytes.Buffer
}

func (s *memorySink) open() (io.WriteCloser, error) {
	if s.failOpen != nil {
		return nil, s.failOpen
	}
	s.opened++
	return sinkFile{s}, nil
}

type sinkFile struct{ s *memorySink }

func (f sinkFile) Write(p []byte) (int, error) {
	if f.s.failWrite != nil {
		return 0, f.s.failWrite
	}
	return f.s.data.Write(p)
}
func (sinkFile) Close() error { return nil }

var epoch = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

func newRecorder(s *memorySink, keepText bool) *Recorder {
	return NewRecorder(s.open, func() time.Time { return epoch }, keepText)
}

func lines(t interface {
	Helper()
	Fatalf(string, ...any)
}, s *memorySink) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.SplitAfter(s.data.String(), "\n") {
		if l == "" {
			continue
		}
		if !strings.HasSuffix(l, "\n") {
			t.Fatalf("line %q does not end in a newline", l)
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(l), &rec); err != nil {
			t.Fatalf("line %q: %v", l, err)
		}
		out = append(out, rec)
	}
	return out
}

func TestNoFileWithoutALabel(t *testing.T) {
	tests := []struct {
		name string
		do   func(*Recorder)
	}{
		{"made and dropped", func(*Recorder) {}},
		{"closed", func(r *Recorder) { _ = r.Close() }},
		{"closed twice", func(r *Recorder) { _ = r.Close(); _ = r.Close() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &memorySink{}
			tt.do(newRecorder(s, true))
			if s.opened != 0 || s.data.Len() != 0 {
				t.Errorf("opened %d times, wrote %d bytes; want neither", s.opened, s.data.Len())
			}
		})
	}
}

func TestLabelRoundTrip(t *testing.T) {
	tests := []struct {
		name     string
		label    Label
		keepText bool
		want     map[string]any
	}{
		{"right by hand", Label{Turn: 3, ID: "a2", Verdict: Right, Source: Manual, Text: "Shall I commit them?"}, true,
			map[string]any{"v": 1.0, "at": "2026-11-29T10:00:00Z", "turn": 3.0, "id": "a2", "guess": "decision", "label": "right", "source": "manual", "text": "Shall I commit them?"}},
		{"wrong by hand, no id", Label{Turn: 0, Verdict: Wrong, Source: Manual, Text: "x"}, true,
			map[string]any{"v": 1.0, "at": "2026-11-29T10:00:00Z", "turn": 0.0, "guess": "decision", "label": "wrong", "source": "manual", "text": "x"}},
		{"assumed needs review", Label{Turn: 1, Verdict: Right, Source: Assumed, Text: "Which one?"}, true,
			map[string]any{"v": 1.0, "at": "2026-11-29T10:00:00Z", "turn": 1.0, "guess": "decision", "label": "right", "source": "assumed", "review": true, "text": "Which one?"}},
		{"text kept off", Label{Turn: 2, Verdict: Wrong, Source: Manual, Text: "secret words"}, false,
			map[string]any{"v": 1.0, "at": "2026-11-29T10:00:00Z", "turn": 2.0, "guess": "decision", "label": "wrong", "source": "manual"}},
		{"text with quotes and newlines", Label{Turn: 4, Verdict: Right, Source: Manual, Text: "a \"b\"\nc"}, true,
			map[string]any{"v": 1.0, "at": "2026-11-29T10:00:00Z", "turn": 4.0, "guess": "decision", "label": "right", "source": "manual", "text": "a \"b\"\nc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &memorySink{}
			if err := newRecorder(s, tt.keepText).Record(tt.label); err != nil {
				t.Fatal(err)
			}
			got := lines(t, s)
			if len(got) != 1 {
				t.Fatalf("%d lines, want 1", len(got))
			}
			if len(got[0]) != len(tt.want) {
				t.Errorf("fields %v, want %v", got[0], tt.want)
			}
			for k, v := range tt.want {
				if got[0][k] != v {
					t.Errorf("%s = %v, want %v", k, got[0][k], v)
				}
			}
		})
	}
}

func TestLabelFailuresAreReportedAndRetried(t *testing.T) {
	s := &memorySink{failOpen: errors.New("disk full")}
	r := newRecorder(s, true)
	l := Label{Turn: 1, Verdict: Right, Source: Manual, Text: "t"}
	if err := r.Record(l); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("error %v, want one that says why", err)
	}
	s.failOpen = nil
	if err := r.Record(l); err != nil {
		t.Fatal(err)
	}
	if n := len(lines(t, s)); n != 1 {
		t.Errorf("%d lines after the retry, want 1", n)
	}
	s.failWrite = errors.New("gone")
	if err := r.Record(l); err == nil {
		t.Error("a failed write was not reported")
	}
	if n := len(lines(t, s)); n != 1 {
		t.Errorf("a failed write left %d lines, want 1", n)
	}
}

func TestOneValidLinePerLabel(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := &memorySink{}
		keep := rapid.Bool().Draw(t, "keep")
		r := newRecorder(s, keep)
		labels := rapid.SliceOf(rapid.Custom(func(t *rapid.T) Label {
			return Label{
				Turn:    rapid.IntRange(0, 50).Draw(t, "turn"),
				ID:      rapid.String().Draw(t, "id"),
				Verdict: rapid.SampledFrom([]Verdict{Right, Wrong}).Draw(t, "verdict"),
				Source:  rapid.SampledFrom([]Source{Manual, Assumed}).Draw(t, "source"),
				Text:    rapid.String().Draw(t, "text"),
			}
		})).Draw(t, "labels")
		for _, l := range labels {
			if err := r.Record(l); err != nil {
				t.Fatal(err)
			}
		}
		got := lines(t, s)
		if len(got) != len(labels) {
			t.Fatalf("%d lines for %d labels", len(got), len(labels))
		}
		for i, l := range labels {
			_, hasText := got[i]["text"]
			if got[i]["label"] != string(l.Verdict) || hasText != (keep && l.Text != "") {
				t.Fatalf("line %d = %v for %+v (keep %v)", i, got[i], l, keep)
			}
			if _, review := got[i]["review"]; review != (l.Source == Assumed) {
				t.Fatalf("line %d review = %v for source %s", i, review, l.Source)
			}
		}
	})
}

func TestAFileThatFailedToOpenIsOpenedAgain(t *testing.T) {
	var s memorySink
	failing := true
	// os.OpenFile answers a nil *os.File with its error, which is not a nil io.WriteCloser.
	open := func() (io.WriteCloser, error) {
		if failing {
			var none *os.File
			return none, errors.New("permission denied")
		}
		return s.open()
	}
	r := NewRecorder(open, func() time.Time { return epoch }, true)
	l := Label{Turn: 1, Verdict: Right, Source: Manual, Text: "t"}
	if err := r.Record(l); err == nil {
		t.Fatal("no error from a file that would not open")
	}
	failing = false
	if err := r.Record(l); err != nil {
		t.Fatalf("after the folder came back: %v", err)
	}
	if n := len(lines(t, &s)); n != 1 {
		t.Errorf("%d lines, want 1", n)
	}
}
