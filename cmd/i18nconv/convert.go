package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"i18nconv/internal/checkpoint"
	"i18nconv/internal/convert"
	"i18nconv/internal/formats"
)

func runConvert(args []string) error {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	from := fs.String("from", "", "source format (json|po|csv)")
	to := fs.String("to", "", "target format (json|po|csv)")
	out := fs.String("o", "", "output file (single input only)")
	outDir := fs.String("out-dir", "", "directory for batch outputs")
	yes := fs.Bool("yes", false, "confirm export without prompting")
	ackCheckpoint := fs.Bool("acknowledge-checkpoint", false, "proceed after verifying a checkpoint version conflict")
	if err := fs.Parse(args); err != nil {
		return err
	}
	files := fs.Args()
	if *from == "" || *to == "" || len(files) == 0 {
		return fmt.Errorf("convert requires --from, --to and at least one input file")
	}
	if !formats.Valid(*from) || !formats.Valid(*to) {
		return fmt.Errorf("formats must be one of: %s", strings.Join(formats.Names, ", "))
	}
	if *out != "" && len(files) > 1 {
		return fmt.Errorf("-o is only valid with a single input file")
	}

	mgr, store, err := newManager()
	if err != nil {
		return err
	}

	for _, path := range files {
		if err := convertOne(mgr, store, *from, *to, path, outputPath(*out, *outDir, path, *to), *yes, *ackCheckpoint); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	return nil
}

func outputPath(out, outDir, input, to string) string {
	if out != "" {
		return out
	}
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input)) + "." + to
	if outDir != "" {
		return filepath.Join(outDir, base)
	}
	return filepath.Join(filepath.Dir(input), base)
}

func convertOne(mgr *convert.Manager, store *checkpoint.Store, from, to, inPath, outPath string, yes, ackCheckpoint bool) error {
	content, err := os.ReadFile(inPath)
	if err != nil {
		return err
	}

	// Repeated action? Verify any conflicting checkpoint first.
	action := fmt.Sprintf("convert:%s->%s", from, to)
	cp, conflict, err := store.Verify(action, inPath, content)
	if err != nil {
		return err
	}
	if conflict != nil && !ackCheckpoint {
		return fmt.Errorf(`%v
previous run: output=%s at %s
the stored checkpoint was written by converter version %s (current %s).
Verify the previous output is still valid, then re-run with --acknowledge-checkpoint`,
			conflict, cp.OutputPath, cp.CreatedAt.Format("2006-01-02 15:04:05"),
			conflict.StoredVersion, conflict.CurrentVersion)
	}
	if cp != nil && conflict == nil && cp.InputHash == checkpoint.HashContent(content) {
		fmt.Printf("note: identical conversion already ran at %s (output %s)\n",
			cp.CreatedAt.Format("2006-01-02 15:04:05"), cp.OutputPath)
	}

	job, _, err := mgr.Plan(convert.PlanRequest{
		SourceFormat: from,
		TargetFormat: to,
		SourceName:   inPath,
		Content:      content,
		OutputPath:   outPath,
	})
	if err != nil {
		return err
	}

	fmt.Printf("plan %s -> %s: %s -> %s\n", from, to, inPath, outPath)
	printLoss(job.Loss)

	if !yes && !confirm("export? [y/N] ") {
		if err := mgr.Cancel(job.ID); err != nil {
			return err
		}
		fmt.Println("cancelled; no files written")
		return nil
	}
	written, err := mgr.Confirm(job.ID, content)
	if err != nil {
		return err
	}
	fmt.Println("wrote", written)
	return nil
}

func printLoss(loss convert.LossReport) {
	if loss.Empty() {
		fmt.Println("loss report: none (lossless conversion)")
		return
	}
	fmt.Printf("loss report: %d item(s) cannot be expressed in %s:\n", len(loss.Items), loss.TargetFormat)
	for _, item := range loss.Items {
		fmt.Printf("  - entry %q field %s: %s (%s)\n",
			item.EntryKey, item.Field, strings.Join(item.Values, "; "), item.Reason)
	}
}

func confirm(prompt string) bool {
	fmt.Print(prompt)
	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() {
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(sc.Text()))
	return answer == "y" || answer == "yes"
}

func runRoundtrip(args []string) error {
	fs := flag.NewFlagSet("roundtrip", flag.ContinueOnError)
	from := fs.String("from", "", "source format")
	to := fs.String("to", "", "target format to round-trip through")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	files := fs.Args()
	if *from == "" || *to == "" || len(files) == 0 {
		return fmt.Errorf("roundtrip requires --from, --to and at least one input file")
	}

	failed := false
	for _, path := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		report, err := convert.RoundTripContent(*from, *to, content)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if *asJSON {
			b, _ := json.MarshalIndent(report, "", "  ")
			fmt.Println(string(b))
		} else {
			printRoundTrip(path, report)
		}
		if !report.ExpressibleOK {
			failed = true
		}
	}
	if failed {
		return fmt.Errorf("round-trip found differences in expressible fields")
	}
	return nil
}

func printRoundTrip(path string, r *convert.RoundTripReport) {
	fmt.Printf("round-trip %s: %s -> %s -> %s\n", path, r.SourceFormat, r.TargetFormat, r.SourceFormat)
	printLoss(r.Loss)
	if r.ExpressibleOK {
		fmt.Println("expressible fields: identical after round-trip")
		return
	}
	for _, k := range r.MissingAfter {
		fmt.Printf("  ! entry lost: %q\n", k)
	}
	for _, k := range r.AddedAfter {
		fmt.Printf("  ! entry added: %q\n", k)
	}
	for _, d := range r.FieldDiffs {
		fmt.Printf("  ! entry %q field %s changed: %q -> %q\n", d.EntryKey, d.Field, d.Before, d.After)
	}
}

func runMatrix(args []string) error {
	fs := flag.NewFlagSet("matrix", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print the matrix as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	m := convert.CapabilityMatrix()
	if *asJSON {
		b, _ := json.MarshalIndent(m, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	fmt.Printf("%-20s", "field")
	for _, f := range m.Formats {
		fmt.Printf("  %-6s", f)
	}
	fmt.Println()
	for _, field := range m.Fields {
		fmt.Printf("%-20s", field)
		for _, f := range m.Formats {
			mark := "no"
			if convert.Supports(f, field) {
				mark = "yes"
			}
			fmt.Printf("  %-6s", mark)
		}
		fmt.Println()
	}
	return nil
}
