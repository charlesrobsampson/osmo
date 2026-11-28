package convo_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"pgregory.net/rapid"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "talk")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// lastTurn is the last turn of the file as the reader reads it, with its words.
func lastTurn(t *testing.T, path string) (convo.Turn, string, int) {
	t.Helper()
	res := parseWith(t, fileText(t, path), convo.Options{})
	if len(res.Problems()) > 0 {
		t.Fatalf("problems after reply: %v", res.Problems())
	}
	turns := res.Turns()
	last := turns[len(turns)-1]
	var words []string
	for i := last.Words.Start; i < last.Words.End; i++ {
		w, _ := res.Doc().Word(i)
		words = append(words, w.Text)
	}
	return last, strings.Join(words, " "), len(turns)
}

func TestAppendReply(t *testing.T) {
	const markers = "=== user ===\nHello there.\n\n=== agent id=a1 ===\nShall I go on?\n"
	const jsonl = `{"role":"user","text":"Hello there."}` + "\n" + `{"role":"agent","id":"a1","text":"Shall I go on?"}` + "\n"
	const thread = "=== charles id=c1 ===\nFirst.\n\n=== claude id=k1 ===\nSecond.\n\n=== charles id=c7 ===\nThird.\n\n=== charles id=c3 ===\nOld.\n"
	tests := []struct {
		name   string
		file   string
		opts   convo.Options
		reply  convo.Reply
		wantID string
		want   string // the words of the new turn
		tail   string // what the file must end with, when set
	}{
		{"markers, first id of the role", markers, convo.Options{}, convo.Reply{Role: "user", Text: "Yes, go on."}, "u1", "Yes, go on.", "\n=== user id=u1 ===\nYes, go on.\n"},
		{"jsonl", jsonl, convo.Options{}, convo.Reply{Role: "user", Text: "Yes, go on."}, "u1", "Yes, go on.", `{"role":"user","id":"u1","text":"Yes, go on."}` + "\n"},
		{"thread file: highest number of the initial plus one", thread, convo.Options{}, convo.Reply{Role: "charles", Text: "Thanks."}, "c8", "Thanks.", ""},
		{"initial is lower case", "=== Boss id=b4 ===\nx\n", convo.Options{}, convo.Reply{Role: "Boss", Text: "ok"}, "b5", "ok", ""},
		{"a number another role holds is skipped", "=== a id=u1 ===\nx\n\n=== b id=u2 ===\ny\n", convo.Options{}, convo.Reply{Role: "user", Text: "z"}, "u3", "z", ""},
		{"missing final newline", strings.TrimSuffix(markers, "\n"), convo.Options{}, convo.Reply{Role: "user", Text: "Fine."}, "u1", "Fine.", ""},
		{"jsonl missing final newline", strings.TrimSuffix(jsonl, "\n"), convo.Options{}, convo.Reply{Role: "user", Text: "Fine."}, "u1", "Fine.", ""},
		{"blank line already there", markers + "\n", convo.Options{}, convo.Reply{Role: "user", Text: "Fine."}, "u1", "Fine.", "\n=== user id=u1 ===\nFine.\n"},
		{"empty file is plain text", "", convo.Options{}, convo.Reply{Role: "user", Text: "First."}, "u1", "First.", "=== user id=u1 ===\nFirst.\n"},
		{"forced jsonl on an empty file", "", convo.Options{Format: convo.JSONL}, convo.Reply{Role: "user", Text: "First."}, "u1", "First.", `{"role":"user","id":"u1","text":"First."}` + "\n"},
		{"a bad marker line in the reply stays text too", markers, convo.Options{}, convo.Reply{Role: "user", Text: "=== two words ==="}, "u1", "=== two words ===", ""},
		{"a reply that looks like a marker stays text", markers, convo.Options{}, convo.Reply{Role: "user", Text: "Like this:\n=== agent ===\nno"}, "u1", "Like this: === agent === no", ""},
		{"trailing blank lines are dropped", markers, convo.Options{}, convo.Reply{Role: "user", Text: "Done.\n\n\n"}, "u1", "Done.", "Done.\n"},
		{"jsonl text with quotes and newlines", jsonl, convo.Options{}, convo.Reply{Role: "user", Text: "She said \"hi\".\nThen (left)."}, "u1", `She said "hi". Then (left).`, ""},
		{"jsonl role with a space", jsonl, convo.Options{}, convo.Reply{Role: "my boss", Text: "ok"}, "m1", "ok", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFile(t, tt.file)
			id, err := convo.AppendReply(path, tt.opts, tt.reply)
			if err != nil {
				t.Fatalf("AppendReply: %v", err)
			}
			if id != tt.wantID {
				t.Errorf("id = %q, want %q", id, tt.wantID)
			}
			got := fileText(t, path)
			if !strings.HasPrefix(got, tt.file) {
				t.Errorf("earlier bytes changed:\n%q\nbefore:\n%q", got, tt.file)
			}
			if tt.tail != "" && !strings.HasSuffix(got, tt.tail) {
				t.Errorf("file ends %q, want %q", got[len(got)-min(len(got), len(tt.tail)+10):], tt.tail)
			}
			turn, words, n := lastTurn(t, path)
			wantRole := strings.TrimSpace(tt.reply.Role)
			if turn.Role != wantRole || turn.ID != tt.wantID || words != tt.want {
				t.Errorf("last turn = %s %s %q, want %s %s %q", turn.Role, turn.ID, words, wantRole, tt.wantID, tt.want)
			}
			if before := len(parseWith(t, tt.file, convo.Options{}).Turns()); n != before+1 {
				t.Errorf("turns = %d, want %d", n, before+1)
			}
		})
	}
}

func TestAppendReplyRefuses(t *testing.T) {
	claude := convo.ClaudeCode()
	tests := []struct {
		name  string
		file  string
		opts  convo.Options
		reply convo.Reply
		want  error
	}{
		{"agent transcript found by its first line", mustRead(t, "testdata/claudecode.jsonl"), convo.Options{Adapters: []convo.Adapter{claude}}, convo.Reply{Role: "user", Text: "hi"}, convo.ErrReadOnly},
		{"agent transcript named", mustRead(t, "testdata/claudecode.jsonl"), convo.Options{Adapters: []convo.Adapter{claude}, Adapter: "claude-code"}, convo.Reply{Role: "user", Text: "hi"}, convo.ErrReadOnly},
		{"empty text", "=== a ===\nx\n", convo.Options{}, convo.Reply{Role: "user", Text: " \n\t\n"}, convo.ErrEmptyReply},
		{"empty role", "=== a ===\nx\n", convo.Options{}, convo.Reply{Role: " ", Text: "hi"}, convo.ErrBadRole},
		{"role with a space in markers", "=== a ===\nx\n", convo.Options{}, convo.Reply{Role: "my boss", Text: "hi"}, convo.ErrBadRole},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFile(t, tt.file)
			if _, err := convo.AppendReply(path, tt.opts, tt.reply); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if tt.want == convo.ErrReadOnly {
				if err := convo.CanReply(path, tt.opts); !errors.Is(err, tt.want) {
					t.Errorf("CanReply = %v, want %v", err, tt.want)
				}
			}
			if got := fileText(t, path); got != tt.file {
				t.Errorf("file changed by a refused reply")
			}
		})
	}
	if _, err := convo.AppendReply(filepath.Join(t.TempDir(), "none"), convo.Options{}, convo.Reply{Role: "user", Text: "hi"}); err == nil {
		t.Error("a missing file was created or accepted")
	}
}

func TestCanReply(t *testing.T) {
	path := writeFile(t, "=== a ===\nx\n")
	if err := convo.CanReply(path, convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}}); err != nil {
		t.Errorf("a plain conversation: %v", err)
	}
	if err := convo.CanReply(filepath.Join(t.TempDir(), "none"), convo.Options{}); err == nil {
		t.Error("a missing file can be replied to")
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A writer racing a follower: whatever the follower has read at any moment parses
// without problems, because each reply lands whole.
func TestAppendReplyWhileFollowing(t *testing.T) {
	for name, start := range map[string]string{"markers": "=== agent ===\nstart\n", "jsonl": `{"role":"agent","text":"start"}` + "\n"} {
		t.Run(name, func(t *testing.T) {
			path := writeFile(t, start)
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 50; i++ {
					if _, err := convo.AppendReply(path, convo.Options{}, convo.Reply{Role: "user", Text: "reply number " + strings.Repeat("word ", 40)}); err != nil {
						t.Error(err)
						return
					}
				}
			}()
			fl := convo.NewFollower(convo.Auto, nil)
			var read int
			for i := 0; i < 200; i++ {
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				fl.Reset()
				read = 0
				if err := fl.Write(b); err != nil {
					t.Fatal(err)
				}
				// Only complete lines count, so a half-written line would show as a problem or a short turn.
				if p := fl.Result().Problems(); len(p) > 0 {
					t.Fatalf("problems while a writer appends: %v", p)
				}
				read = len(fl.Result().Turns())
			}
			wg.Wait()
			if _, _, n := lastTurn(t, path); n != 51 {
				t.Errorf("turns = %d, want 51 (last follower view had %d)", n, read)
			}
		})
	}
}

func TestAppendReplyProperty(t *testing.T) {
	root := t.TempDir()
	text := rapid.StringMatching(`[a-zA-Z0-9][a-zA-Z0-9 .,:=!"'<>&#*-]{0,19}`)
	rapid.Check(t, func(t *rapid.T) {
		jsonl := rapid.Bool().Draw(t, "jsonl")
		role := rapid.SampledFrom([]string{"user", "charles", "Zed", "x"}).Draw(t, "role")
		f := convo.Text
		if jsonl {
			f = convo.JSONL
		}
		dir, err := os.MkdirTemp(root, "p")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "talk")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for i := 0; i < rapid.IntRange(1, 6).Draw(t, "n"); i++ {
			before, _ := os.ReadFile(path)
			body := strings.Join(rapid.SliceOfN(text, 1, 3).Draw(t, "lines"), "\n")
			id, err := convo.AppendReply(path, convo.Options{Format: f}, convo.Reply{Role: role, Text: body})
			if err != nil {
				t.Fatal(err)
			}
			if seen[id] {
				t.Fatalf("id %s given twice", id)
			}
			seen[id] = true
			after, _ := os.ReadFile(path)
			if !strings.HasPrefix(string(after), string(before)) {
				t.Fatalf("earlier bytes changed")
			}
			res, err := convo.Parse(strings.NewReader(string(after)), f)
			if err != nil || len(res.Problems()) > 0 {
				t.Fatalf("parse after reply: %v %v", err, res.Problems())
			}
			turns := res.Turns()
			if last := turns[len(turns)-1]; last.Role != role || last.ID != id || len(turns) != len(seen) {
				t.Fatalf("last turn %+v after %d replies", last, len(seen))
			}
		}
	})
}
