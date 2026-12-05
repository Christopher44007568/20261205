package web

import "embed"

// Assets embeds the local demo page (HTML, CSS and the orientation adapter
// scripts) into the controller binary. The adapter is scoped to this single
// local demo page; there is no generic remote integration.
//
//go:embed index.html styles.css orientation-core.js app.js
var Assets embed.FS
