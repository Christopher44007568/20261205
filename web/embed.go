package web

import "embed"

// FS contains the static workbench. No build step is required.
//
//go:embed index.html styles.css js
var FS embed.FS
