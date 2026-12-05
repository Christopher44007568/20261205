// Package web embeds the static front-end assets into the server binary so
// the Go proxy can serve the whole Grid Area Editor from one origin.
package web

import "embed"

//go:embed index.html styles.css layout-core.js flow-client.js grid-editor.js app.js favicon.svg
var assets embed.FS

// Assets returns the embedded front-end file system.
func Assets() embed.FS {
	return assets
}
