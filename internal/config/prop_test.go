package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestStripProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := []byte(rapid.StringOfN(rapid.SampledFrom([]rune("\"/*\\\n\r a1é")), 0, 60, -1).Draw(t, "text"))
		out, err := Strip(in)
		if err != nil {
			return
		}
		if len(out) != len(in) {
			t.Fatalf("length %d became %d", len(in), len(out))
		}
		for i := range in {
			if (in[i] == '\n') != (out[i] == '\n') || (in[i] == '\r') != (out[i] == '\r') {
				t.Fatalf("line break moved at %d: %q -> %q", i, in, out)
			}
			if in[i] != out[i] && out[i] != ' ' {
				t.Fatalf("byte %d changed to %q, not a space: %q -> %q", i, out[i], in, out)
			}
		}
		again, err := Strip(out)
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("not idempotent: %q -> %q -> %q (%v)", in, out, again, err)
		}
	})
}

func TestStripLeavesPlainJSONAlone(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in, _ := json.MarshalIndent(map[string]any{
			"a": rapid.String().Draw(t, "a"),
			"b": []any{rapid.Float64().Filter(func(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }).Draw(t, "n")},
		}, "", "  ")
		out, err := Strip(in)
		if err != nil || !bytes.Equal(out, in) {
			t.Fatalf("Strip changed plain JSON %q -> %q (%v)", in, out, err)
		}
	})
}

func TestRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		top := map[string]any{}
		groups := map[string]map[string]any{}
		for _, o := range options {
			if g, _, ok := strings.Cut(o.key, "."); ok {
				groups[g] = map[string]any{}
			}
		}
		for _, o := range options {
			var v any
			hi := math.Min(o.max, 1e6)
			switch o.ptr(&Config{}).(type) {
			case *string:
				v = ""
				if o.enum != nil { // layout and theme name saved sections
					v = rapid.SampledFrom(o.enum).Draw(t, o.key)
				}
			case *int:
				v = rapid.IntRange(int(o.min), int(hi)).Draw(t, o.key)
			case *float64:
				v = rapid.Float64Range(o.min, hi).Draw(t, o.key)
			}
			if g, leaf, ok := strings.Cut(o.key, "."); ok {
				groups[g][leaf] = v
			} else if rapid.Bool().Draw(t, o.key+" present") {
				top[o.key] = v
			}
		}
		for g, m := range groups {
			top[g] = m
		}
		text, _ := json.MarshalIndent(top, "", "  ")
		got, err := Parse(append([]byte("// c\n"), text...))
		if err != nil {
			t.Fatalf("Parse(%s): %v", text, err)
		}
		want := Default()
		for _, o := range options {
			key, v := o.key, any(nil)
			if g, leaf, ok := strings.Cut(key, "."); ok {
				v = groups[g][leaf]
			} else if x, ok := top[key]; ok {
				v = x
			} else {
				continue
			}
			b, _ := json.Marshal(v)
			if err := json.Unmarshal(b, o.ptr(&want)); err != nil {
				t.Fatal(err)
			}
		}
		if got != want {
			t.Fatalf("got %+v, want %+v from %s", got, want, text)
		}
	})
}

func TestColorRangeProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		o := rapid.SampledFrom(colorOptions).Draw(t, "role")
		n := rapid.IntRange(-300, 600).Draw(t, "number")
		_, leaf, _ := strings.Cut(o.key, ".")
		_, err := Parse([]byte(fmt.Sprintf(`{"colors": {%q: %d}}`, leaf, n)))
		if inRange := n >= int(o.min) && n <= 255; inRange != (err == nil) {
			t.Fatalf("%s %d: error %v", o.key, n, err)
		}
		if err != nil && !strings.Contains(err.Error(), o.key) {
			t.Fatalf("error %q does not name %s", err, o.key)
		}
	})
}

func TestParseNeverPanics(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		in := rapid.SliceOf(rapid.Byte()).Draw(t, "bytes")
		if rapid.Bool().Draw(t, "jsonish") {
			in = []byte(rapid.StringOfN(rapid.SampledFrom([]rune("{}[]:,\"/*\n wpm0123.-eblocks")), 0, 80, -1).Draw(t, "jsonish text"))
		}
		_, err := Parse(in)
		var e *Error
		if err != nil {
			e, _ = err.(*Error)
			if e == nil {
				t.Fatalf("error is %T, want *Error: %v", err, err)
			}
			if lines := 1 + bytes.Count(in, []byte("\n")); e.Line < 1 || e.Line > lines {
				t.Fatalf("line %d outside 1..%d for %q", e.Line, lines, in)
			}
		}
	})
}
