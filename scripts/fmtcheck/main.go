package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	out, err := exec.Command("gofmt", "-l", ".").Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to run gofmt: %v\n", err)
		os.Exit(1)
	}
	trimmed := strings.TrimSpace(string(bytes.TrimSpace(out)))
	if trimmed != "" {
		fmt.Fprintln(os.Stderr, "Unformatted Go files (run 'make fmt'):")
		fmt.Fprintln(os.Stderr, trimmed)
		os.Exit(1)
	}
	fmt.Println("gofmt OK")
}
