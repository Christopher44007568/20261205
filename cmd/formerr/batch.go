package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"formerr/internal/formerr"
)

type batchInput struct {
	Records []formerr.BatchRecord `json:"records"`
}

type batchRunOutput struct {
	Run             int                  `json:"run"`
	Report          *formerr.BatchReport `json:"report"`
	ExecutionCounts map[string]int       `json:"executionCounts"`
}

func runBatch(args []string) error {
	flags := flag.NewFlagSet("batch", flag.ContinueOnError)
	inputPath := flags.String("input", "", "path to batch records JSON")
	repeat := flags.Int("repeat", 1, "number of times to process the batch with one ledger (retry demo)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *inputPath == "" {
		return fmt.Errorf("--input is required")
	}
	if *repeat < 1 {
		*repeat = 1
	}
	raw, err := os.ReadFile(*inputPath)
	if err != nil {
		return err
	}
	var input batchInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return fmt.Errorf("parse %s: %w", *inputPath, err)
	}

	ledger := formerr.NewLedger()
	processor := formerr.NewBatchProcessor(formerr.NewPresenter(), ledger)
	runs := make([]batchRunOutput, 0, *repeat)
	for run := 1; run <= *repeat; run++ {
		report := processor.Process(input.Records)
		counts := make(map[string]int, len(input.Records))
		for _, record := range input.Records {
			counts[record.ID] = ledger.ExecutionCount(record.ID)
		}
		runs = append(runs, batchRunOutput{Run: run, Report: report, ExecutionCounts: counts})
		succeeded, failed := report.PartitionIDs()
		fmt.Fprintf(os.Stderr, "run %d: %d succeeded %v, %d failed %v (replayed %v)\n",
			run, len(report.Succeeded), succeeded, len(report.Failed), failed, report.Replayed)
	}

	encoded, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}
