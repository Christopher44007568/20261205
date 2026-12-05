package web

import "embed"

// Assets embeds the admin console (HTML/CSS/JS) into the Go binary so the
// local service is a single self-contained process.
//
//go:embed index.html styles.css app.js
var Assets embed.FS
