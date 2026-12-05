// Package web embeds the static frontend (index.html and assets) into the
// Go binary so the local service is a single runnable artifact.
package web

import "embed"

// FS contains the frontend files rooted at the web directory.
//
//go:embed index.html assets
var FS embed.FS
