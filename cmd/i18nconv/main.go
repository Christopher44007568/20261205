// i18nconv converts translation resources between JSON, PO and CSV while
// preserving comments, context keys and plural information, and reports any
// content the target format cannot express.
package main

import (
	"fmt"
	"os"

	"i18nconv/internal/checkpoint"
	"i18nconv/internal/convert"
)

const checkpointDir = ".i18nconv/checkpoints"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "convert":
		err = runConvert(os.Args[2:])
	case "roundtrip":
		err = runRoundtrip(os.Args[2:])
	case "matrix":
		err = runMatrix(os.Args[2:])
	case "serve":
		err = runServe(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `i18nconv - translation resource format converter

Usage:
  i18nconv convert   --from FMT --to FMT [-o OUT] [--yes] [--out-dir DIR] FILE...
  i18nconv roundtrip --from FMT --to FMT FILE...
  i18nconv matrix
  i18nconv serve     [--addr :8080]

Formats: json, po, csv

convert plans each conversion, prints the loss report, and only writes the
output file after confirmation (--yes, or interactive y). Existing files are
never overwritten.
`)
}

func newManager() (*convert.Manager, *checkpoint.Store, error) {
	store, err := checkpoint.NewStore(checkpointDir)
	if err != nil {
		return nil, nil, err
	}
	return convert.NewManager(store), store, nil
}
