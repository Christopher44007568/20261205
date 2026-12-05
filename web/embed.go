// Package web embeds the container-query card orchestrator front end so the
// Go server can serve the page and the mock API from one origin.
package web

import "embed"

//go:embed index.html styles.css app.js card-orchestrator.js layout-core.js record-store.js favicon.svg
var assets embed.FS

// Assets returns the embedded front-end file system (files at its root).
func Assets() embed.FS {
	return assets
}
