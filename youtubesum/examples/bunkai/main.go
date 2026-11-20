package main

import (
	"fmt"
	"os"

	"github.com/masacento/youtubesum/bunkai"
)

func main() {
	// Use current directory or specify one as command line argument
	path := ""
	if len(os.Args) <= 1 {
		fmt.Println("Usage: explain <path>")
		os.Exit(1)
	}
	path = os.Args[1]

	text, err := os.ReadFile(path)
	if err != nil {
		fmt.Printf("Error reading file: %v\n", err)
		os.Exit(1)
	}

	ss := bunkai.SegmentSentences(string(text))
	for _, s := range ss {
		fmt.Println(s)
	}

}
