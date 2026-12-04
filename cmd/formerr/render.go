package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"formerr/internal/formerr"
	"formerr/internal/render"
)

// renderInput is the JSON file format for the render command.
type renderInput struct {
	Locale  string                `json:"locale"`
	Data    formerr.FormData      `json:"data"`
	Records []formerr.ErrorRecord `json:"records"`
}

func runRender(args []string) error {
	flags := flag.NewFlagSet("render", flag.ContinueOnError)
	inputPath := flags.String("input", "", "path to render input JSON")
	localeOverride := flags.String("locale", "", "override locale (zh-CN/en-US/ja-JP)")
	htmlPath := flags.String("html", "", "write rendered HTML to this path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *inputPath == "" {
		return fmt.Errorf("--input is required")
	}
	raw, err := os.ReadFile(*inputPath)
	if err != nil {
		return err
	}
	var input renderInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return fmt.Errorf("parse %s: %w", *inputPath, err)
	}
	locale := input.Locale
	if *localeOverride != "" {
		locale = *localeOverride
	}

	presenter := formerr.NewPresenter()
	presentation, err := presenter.Render(locale, input.Records)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(presentation, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))

	if *htmlPath != "" {
		page, err := render.RenderHTML(presentation, input.Data)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*htmlPath, []byte(page), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "HTML written to %s\n", *htmlPath)
	}
	return nil
}
