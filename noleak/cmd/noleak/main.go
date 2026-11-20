package main

import (
	"fmt"
	"os"

	"noleak/internal/noleak"
)

func main() {
	if err := noleak.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "noleak:", err)
		os.Exit(1)
	}
}
