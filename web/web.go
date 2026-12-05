// Package web embeds the browser simulator frontend so the Go server binary
// can serve the UI even when launched from another working directory.
package web

import "embed"

// Assets contains index.html, styles.css and the vanilla JS modules.
//
//go:embed index.html styles.css app.js negotiate.js
var Assets embed.FS
