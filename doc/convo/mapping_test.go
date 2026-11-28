package convo_test

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

// zed is a made-up tool: nothing in osmo knows it but this mapping.
var zed = convo.Mapping{
	Name: "zed", Role: "meta.who", Text: "body", ID: "n", Tool: "call.name",
	User: []string{"human"}, Agent: []string{"bot"},
}

const zedSession = `{"meta":{"who":"human"},"n":1,"body":"Run the build."}
{"meta":{"who":"bot"},"n":2,"body":["Running it.",{"text":"Wait."}]}
{"meta":{"who":"bot"},"n":2,"call":{"name":"sh"},"body":"make"}
{"meta":{"who":"system"},"body":"banner"}
{"meta":{"who":"bot"},"n":3,"body":"Done."}
`

func TestMappingReadsAMadeUpToolFromConfigOnly(t *testing.T) {
	zedAdapter, err := convo.NewMapping(zed)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		show    convo.Show
		outline []string
	}{
		{"text", convo.ShowText, []string{"user", "agent", "agent"}},
		{"tools", convo.ShowTools, []string{"user", "agent", "  tool: sh", "agent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := convo.ParseWith(strings.NewReader(zedSession), convo.Options{Adapters: []convo.Adapter{convo.ClaudeCode(), zedAdapter}, Show: tt.show})
			if err != nil {
				t.Fatal(err)
			}
			if got := headingOutline(res); strings.Join(got, "|") != strings.Join(tt.outline, "|") {
				t.Errorf("outline = %q, want %q", got, tt.outline)
			}
			if res.Adapter() != "zed" || res.Skipped() != 1 {
				t.Errorf("adapter %q, skipped %d; want zed and the system line skipped", res.Adapter(), res.Skipped())
			}
			if got := turnText(res, 1); !strings.HasPrefix(got, "Running it. Wait.") {
				t.Errorf("agent turn = %q, want the list of texts joined", got)
			}
		})
	}
}

func TestMappingWithoutRoleValuesUsesTheRoleAsWritten(t *testing.T) {
	a, _ := convo.NewMapping(convo.Mapping{Name: "plain", Role: "r", Text: "t"})
	res, _ := convo.ParseWith(strings.NewReader(`{"r":"narrator","t":"Once."}`+"\n"+`{"r":"","t":"x"}`+"\n"), convo.Options{Adapters: []convo.Adapter{a}, Adapter: "plain"})
	if res.TurnCount() != 1 || res.Turns()[0].Role != "narrator" || res.Skipped() != 1 {
		t.Errorf("turns %+v, skipped %d; want one narrator turn and the empty role skipped", res.Turns(), res.Skipped())
	}
}

func TestMappingRejectsAnInvalidDescription(t *testing.T) {
	tests := []struct {
		name string
		m    convo.Mapping
		want string
	}{
		{"no name", convo.Mapping{Role: "r", Text: "t"}, "name"},
		{"spaces in the name", convo.Mapping{Name: "a b", Role: "r", Text: "t"}, "name"},
		{"a built-in format", convo.Mapping{Name: "text", Role: "r", Text: "t"}, "format"},
		{"no role", convo.Mapping{Name: "x", Text: "t"}, "role"},
		{"no text", convo.Mapping{Name: "x", Role: "r"}, "text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := convo.NewMapping(tt.m); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want one naming %q", err, tt.want)
			}
		})
	}
}

func TestMappingBadLineIsAProblemWithoutItsText(t *testing.T) {
	a, _ := convo.NewMapping(zed)
	res, _ := convo.ParseWith(strings.NewReader("private words\n"), convo.Options{Adapters: []convo.Adapter{a}, Adapter: "zed"})
	if ps := res.Problems(); len(ps) != 1 || ps[0].Line != 1 || strings.Contains(ps[0].Reason, "private") {
		t.Errorf("problems = %+v", ps)
	}
}

func TestMappingDoesNotRecognizeOtherJSON(t *testing.T) {
	a, _ := convo.NewMapping(zed)
	res, _ := convo.ParseWith(strings.NewReader(`{"role":"user","text":"hi"}`+"\n"), convo.Options{Adapters: []convo.Adapter{a}})
	if res.Adapter() != "" {
		t.Errorf("adapter = %q, want none", res.Adapter())
	}
}
