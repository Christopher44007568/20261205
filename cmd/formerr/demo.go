package main

import (
	"fmt"
	"os"
	"strings"
)

type demoChecker struct {
	failures int
	checks   int
}

func (c *demoChecker) check(condition bool, name string, detail ...any) {
	c.checks++
	if condition {
		fmt.Printf("  PASS  %s\n", name)
		return
	}
	c.failures++
	parts := make([]string, 0, len(detail))
	for _, value := range detail {
		parts = append(parts, fmt.Sprint(value))
	}
	message := strings.Join(parts, " ")
	if message == "" {
		fmt.Printf("  FAIL  %s\n", name)
	} else {
		fmt.Printf("  FAIL  %s -- %s\n", name, message)
	}
}

func (c *demoChecker) section(title string) {
	fmt.Printf("\n== %s ==\n", title)
}

// runDemo executes the end-to-end acceptance matrix and exits non-zero when
// any invariant is violated. It is both a human-readable demo and an
// executable specification of the task requirements.
func runDemo() {
	checker := &demoChecker{}
	fmt.Println("formerr — 多语言表单错误呈现器 · 验收场景演示")

	demoThreeLocales(checker)
	demoUnknownCode(checker)
	demoLanguageSwitchData(checker)
	demoMerge(checker)
	demoIncrementalDelete(checker)
	demoBatchRetry(checker)
	demoVersionCandidates(checker)
	demoHTML(checker)

	fmt.Printf("\n%d/%d checks passed", checker.checks-checker.failures, checker.checks)
	if checker.failures > 0 {
		fmt.Printf(" (%d FAILED)\n", checker.failures)
		fmt.Println("DEMO FAILED")
		os.Exit(1)
	}
	fmt.Println(" — ALL CHECKS PASSED")
}
