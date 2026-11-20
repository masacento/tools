package main

import (
	"bufio"
	"fmt"
	"log"
	"os"

	"github.com/pkoukk/tiktoken-go"
)

// Tokenize initializes the tokenizer, reads the file, and returns the token count
func Tokenize(filePath string) (int, error) {
	// Use the cl100k_base encoding (same as GPT-3.5 and GPT-4)
	encoding := "cl100k_base"

	// Get the tiktoken encoding
	tke, err := tiktoken.GetEncoding(encoding)
	if err != nil {
		return 0, fmt.Errorf("getEncoding: %v", err)
	}

	// Read from the file
	file, err := os.Open(filePath)
	if err != nil {
		return 0, fmt.Errorf("failed to open file: %v", err)
	}
	defer file.Close()

	// Read the entire file content
	scanner := bufio.NewScanner(file)
	var content string
	for scanner.Scan() {
		content += scanner.Text() + " "
	}

	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("error reading file: %v", err)
	}

	// Trim trailing space
	if len(content) > 0 {
		content = content[:len(content)-1]
	}

	// Encode the content
	tokens := tke.Encode(content, nil, nil)

	// Return the token count
	return len(tokens), nil
}

func main() {
	// Check if a file path was provided
	if len(os.Args) < 2 {
		log.Fatalf("Please provide a file path as an argument")
	}

	// Tokenize the file
	tokenCount, err := Tokenize(os.Args[1])
	if err != nil {
		log.Fatalf("Tokenization failed: %v", err)
	}

	// Print the token count
	fmt.Printf("Token count: %d\n", tokenCount)
}
