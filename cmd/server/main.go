// Command server runs the conditional form rule simulator.
package main

import (
	"flag"
	"log"
	"net/http"
	"path/filepath"

	"formrulesim/internal/form"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for persisted state")
	policy := flag.String("stale-policy", "audit", "expired callback policy: audit or discard")
	flag.Parse()

	abs, err := filepath.Abs(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	store, err := form.NewStore(abs)
	if err != nil {
		log.Fatal(err)
	}
	app := form.NewApp(store, form.StaleCallbackPolicy(*policy))
	runner := form.NewOrderedRunner(app)
	handler, err := app.Handler(runner)
	if err != nil {
		log.Fatal(err)
	}

	if err := seedDemoForms(store); err != nil {
		log.Printf("seed warning: %v", err)
	}

	log.Printf("条件表单规则模拟器 listening on %s (data=%s, stale-policy=%s)",
		*addr, abs, *policy)
	srv := &http.Server{Addr: *addr, Handler: handler}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func seedDemoForms(store *form.Store) error {
	for _, d := range form.DemoForms() {
		if _, err := store.GetForm(d.ID); err == nil {
			continue
		}
		if err := store.SaveForm(d); err != nil {
			return err
		}
	}
	return nil
}
