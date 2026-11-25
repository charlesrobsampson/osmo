package main

import (
	"fmt"
	"io"
	"os"
)

const version = "0.0.0"

func main() {
	run(os.Stdout)
}

func run(w io.Writer) {
	fmt.Fprintf(w, "osmo %s\n", version)
}
