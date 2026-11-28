package convo_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func turnText(res *convo.Result, i int) string {
	var words []string
	for p := res.Turns()[i].Words.Start; p < res.Turns()[i].Words.End; p++ {
		w, _ := res.Doc().Word(p)
		words = append(words, w.Text)
	}
	return strings.Join(words, " ")
}

func TestClaudeCodeSessionInEachShowState(t *testing.T) {
	session := readTestdata(t, "claudecode.jsonl")
	tests := []struct {
		name    string
		show    convo.Show
		outline []string
		agent   string // text of the first agent turn with its nested parts
	}{
		{"text", convo.ShowText, []string{"user", "agent", "agent", "user", "agent"}, "Listing them now."},
		{"tools", convo.ShowTools, []string{"user", "agent", "  tool: Bash", "  result", "agent", "user", "agent"}, "Listing them now. ls -la a.go b.go"},
		{"all", convo.ShowAll, []string{"user", "agent", "  thinking", "  tool: Bash", "  result", "agent", "user", "agent"}, "Listing them now. I should run ls. ls -la a.go b.go"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := convo.ParseWith(strings.NewReader(session), convo.Options{
				Adapters: []convo.Adapter{convo.ClaudeCode()}, Show: tt.show,
				Patterns: []*regexp.Regexp{regexp.MustCompile(`\?\s*$`)},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := headingOutline(res); strings.Join(got, "|") != strings.Join(tt.outline, "|") {
				t.Errorf("outline = %q, want %q", got, tt.outline)
			}
			if got := turnText(res, 0); got != "Please list the files." {
				t.Errorf("first turn = %q, injected reminder should be gone", got)
			}
			if got := turnText(res, 1); got != tt.agent {
				t.Errorf("agent turn = %q, want %q", got, tt.agent)
			}
			if res.Adapter() != "claude-code" || res.Skipped() != 4 || len(res.Problems()) != 0 {
				t.Errorf("adapter %q, skipped %d, problems %v; want claude-code, 4, none", res.Adapter(), res.Skipped(), res.Problems())
			}
			turns := res.Turns()
			if !turns[2].Guess || turns[0].Guess {
				t.Errorf("guess marks: agent question %v, user %v; want true, false", turns[2].Guess, turns[0].Guess)
			}
		})
	}
}

func TestClaudeCodeHalfWrittenLastLine(t *testing.T) {
	session := readTestdata(t, "claudecode.jsonl")
	half := readTestdata(t, "claudecode_half.tail")
	fl, _ := convo.NewFollowerWith(convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}})
	if err := fl.Write([]byte(session + half)); err != nil {
		t.Fatal(err)
	}
	res := fl.Result()
	if res.TurnCount() != 5 || len(res.Problems()) != 0 {
		t.Errorf("while writing: %d turns, problems %v; want 5 turns and the half line held back", res.TurnCount(), res.Problems())
	}
	if err := fl.Close(); err != nil {
		t.Fatal(err)
	}
	ps := fl.Result().Problems()
	if len(ps) != 1 || ps[0].Line != 15 || strings.Contains(ps[0].Reason, "msg_4") {
		t.Errorf("after the end: problems %+v, want line 15 without its text", ps)
	}
}

func TestClaudeCodeAutoDetection(t *testing.T) {
	adapters := []convo.Adapter{convo.ClaudeCode()}
	tests := []struct {
		name, in, adapter string
	}{
		{"a session file", readTestdata(t, "claudecode.jsonl"), "claude-code"},
		{"a session that opens with a user line", `{"type":"user","uuid":"u","message":{"content":"hi"}}` + "\n", "claude-code"},
		{"a plain log", "2026-01-01 started\n2026-01-01 stopped\n", ""},
		{"conversation json lines", `{"role":"user","text":"hi"}` + "\n", ""},
		{"json of another tool", `{"type":"event","data":1}` + "\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := convo.ParseWith(strings.NewReader(tt.in), convo.Options{Adapters: adapters})
			if err != nil {
				t.Fatal(err)
			}
			if res.Adapter() != tt.adapter {
				t.Errorf("adapter = %q, want %q", res.Adapter(), tt.adapter)
			}
		})
	}
}

func TestClaudeCodeBadLinesAreProblemsWithoutText(t *testing.T) {
	in := `{"type":"user","uuid":"u1","message":{"content":"first"}}` + "\n" +
		`this is not json but has secret words` + "\n" +
		`{"type":"user","uuid":"u2","message":{"content":42}}` + "\n" +
		`{"type":"user","uuid":"u3","message":{"content":"last"}}` + "\n"
	res, _ := convo.ParseWith(strings.NewReader(in), convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}, Adapter: "claude-code"})
	ps := res.Problems()
	if len(ps) != 2 || ps[0].Line != 2 || ps[1].Line != 3 {
		t.Fatalf("problems = %+v, want lines 2 and 3", ps)
	}
	for _, p := range ps {
		if strings.Contains(p.Reason, "secret") {
			t.Errorf("reason %q repeats the line", p.Reason)
		}
	}
	if res.TurnCount() != 2 {
		t.Errorf("turns = %d, want the good lines kept", res.TurnCount())
	}
}

func TestClaudeCodeToolInputIsAOneLineSummary(t *testing.T) {
	in := `{"type":"assistant","uuid":"a","message":{"id":"m","content":[` +
		`{"type":"tool_use","name":"Write","input":{"file_path":"/tmp/x.go","content":"line one\nline two with a secret"}},` +
		`{"type":"tool_use","name":"Odd","input":{"count":3}}]}}` + "\n"
	res, _ := convo.ParseWith(strings.NewReader(in), convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}, Show: convo.ShowTools})
	if got, want := turnText(res, 0), "/tmp/x.go"; strings.Contains(got, "secret") || !strings.Contains(got, want) {
		t.Errorf("tool call words = %q, want the file path and no content", got)
	}
	if got := headingOutline(res); len(got) != 3 || got[2] != "  tool: Odd" {
		t.Errorf("outline = %q, want a section for a call whose input has nothing to show", got)
	}
}

func TestClaudeCodeIsNotClaimedWithoutItsIdentifiers(t *testing.T) {
	tests := []struct {
		name, first string
		want        bool
	}{
		{"user line with a uuid", `{"type":"user","uuid":"u"}`, true},
		{"line with a session id", `{"type":"queue-operation","sessionId":"s"}`, true},
		{"summary line", `{"type":"summary","leafUuid":"l"}`, true},
		{"snapshot line", `{"type":"file-history-snapshot","messageId":"m"}`, true},
		{"another tool with the same type word", `{"type":"user","text":"x"}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := convo.ClaudeCode().Detect(tt.first); got != tt.want {
				t.Errorf("Detect = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClaudeCodeDropsInjectedTagsWithAttributes(t *testing.T) {
	in := `{"type":"user","uuid":"u","message":{"content":"<system-reminder source=\"hook\">hidden</system-reminder>Shown"}}` + "\n"
	res, _ := convo.ParseWith(strings.NewReader(in), convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode()}})
	if got := turnText(res, 0); got != "Shown" {
		t.Errorf("turn = %q, want only the person's text", got)
	}
}

func TestClaudeCodeAgentName(t *testing.T) {
	line := func(model string) string {
		return `{"type":"assistant","uuid":"a1","sessionId":"s1","message":{"id":"m1","model":"` + model + `","content":[{"type":"text","text":"Hi."}]}}` + "\n"
	}
	user := `{"type":"user","uuid":"u1","sessionId":"s1","message":{"content":"Hello."}}` + "\n"
	tests := []struct {
		name  string
		in    string
		names map[string]string
		want  []string
	}{
		{"claude model", user + line("claude-sonnet-x"), nil, []string{"user", "claude"}},
		{"config wins over the model", user + line("claude-sonnet-x"), map[string]string{"agent": "robin", "user": "charley"}, []string{"charley", "robin"}},
		{"another model is the role", user + line("other-model"), nil, []string{"user", "agent"}},
		{"no model is the role", user + line(""), nil, []string{"user", "agent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := convo.ParseWith(strings.NewReader(tt.in), convo.Options{
				Adapters: []convo.Adapter{convo.ClaudeCode()}, Speaker: convo.SpeakerWords, Names: tt.names,
			})
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range tt.want {
				if got := res.Turns()[i].Speaker; got != want {
					t.Errorf("turn %d speaker = %q, want %q", i, got, want)
				}
				if got := turnText(res, i); !strings.HasPrefix(got, "from: "+want+" ") {
					t.Errorf("turn %d words = %q, want them to start with from: %s", i, got, want)
				}
			}
		})
	}
}
