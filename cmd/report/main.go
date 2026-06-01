package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	reportPath := flag.String("path", "tests/loadtest/report.md", "Path to a markdown report")
	flag.Parse()

	data, err := os.ReadFile(*reportPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read report: %v\n", err)
		os.Exit(1)
	}

	fmt.Print(string(data))
}
