package edit_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/charlesrobsampson/osmo/edit"
)

func Example() {
	dir, _ := os.MkdirTemp("", "osmo-edit-example-")
	defer os.RemoveAll(dir)
	// A stand-in for the person's editor, which would normally be $EDITOR.
	editor := filepath.Join(dir, "editor")
	os.WriteFile(editor, []byte("#!/bin/sh\nprintf 'Thanks, that works.\\n' >> \"$1\"\n"), 0o755)

	res, err := edit.Run(context.Background(), edit.Request{
		Text:    "Hi,\n",
		Context: "Reply to: can you review this?",
		Editor:  editor,
	})
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("changed=%v cancelled=%v\n%s", res.Changed, res.Cancelled, res.Text)
	// Output:
	// changed=true cancelled=false
	// Hi,
	// Thanks, that works.
}
