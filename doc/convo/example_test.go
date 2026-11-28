package convo_test

import (
	"fmt"
	"strings"

	"github.com/charlesrobsampson/osmo/doc/convo"
)

func ExampleParse() {
	in := "=== user ===\nShall I go on?\n=== agent decision ===\nYes.\n\n## Why\n\nBecause."
	res, _ := convo.Parse(strings.NewReader(in), convo.Auto)
	for _, t := range res.Turns() {
		fmt.Println(t.Role, t.NeedsDecision, t.Words.End-t.Words.Start)
	}
	for _, h := range res.Doc().Headings() {
		fmt.Println(h.Level, h.Title)
	}
	// Output:
	// user false 4
	// agent true 3
	// 1 user
	// 1 agent
	// 3 Why
}

func ExampleFollower() {
	f := convo.NewFollower(convo.Text, nil)
	_ = f.Write([]byte("=== user ===\nFirst qu"))
	fmt.Println(len(f.Result().Turns()), f.Result().Doc().WordCount())
	_ = f.Write([]byte("estion?\n=== agent ===\nAnswer.\n"))
	_ = f.Close()
	fmt.Println(len(f.Result().Turns()), f.Result().Doc().WordCount())
	// Output:
	// 1 0
	// 2 3
}
