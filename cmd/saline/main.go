package main

import (
	"encoding/json"
	"fmt"
	"os"

	"saline/internal/source"
)

func main() {
	if len(os.Args) != 3 || os.Args[1] != "inspect" {
		fmt.Fprintln(os.Stderr, "usage: saline inspect <file>")
		os.Exit(2)
	}
	if err := inspect(os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "saline:", err)
		os.Exit(1)
	}
}

func inspect(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	result, err := source.Inspect(file)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
