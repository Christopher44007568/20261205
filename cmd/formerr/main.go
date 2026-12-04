// Command formerr is the CLI for the multilingual form error presenter:
//   - demo:   run the full acceptance scenario matrix with assertions
//   - render: render a code+params error record file to JSON/HTML
//   - batch:  batch-process records, keeping success/failure apart and
//     replaying retries without duplicate execution
//   - serve:  start the local HTML/JSON demo service
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		runDemo()
		return
	}
	command := os.Args[1]
	args := os.Args[2:]
	var err error
	switch command {
	case "demo", "check":
		runDemo()
	case "render":
		err = runRender(args)
	case "batch":
		err = runBatch(args)
	case "serve":
		err = runServe(args)
	case "-h", "--help", "help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", command)
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`formerr — multilingual form error presenter (code + params, locale-aware)

Usage:
  formerr demo                      Run the acceptance scenario matrix (exit 1 on failure)
  formerr render --input FILE       Render data/render-input.json to a JSON presentation
      [--locale zh-CN|en-US|ja-JP] Override the input locale
      [--html FILE]                Also write the localized HTML form page
  formerr batch --input FILE        Batch-process data/batch-records.json
      [--repeat N]                 Run the batch N times sharing one ledger (retry demo)
  formerr serve [--addr :8080]     Start the HTML form + JSON API demo server
  formerr help                      Show this help

Examples:
  go run ./cmd/formerr demo
  go run ./cmd/formerr render --input data/render-input.json --locale ja-JP --html /tmp/form.html
  go run ./cmd/formerr batch --input data/batch-records.json --repeat 2
  go run ./cmd/formerr serve --addr 127.0.0.1:18099`)
}
