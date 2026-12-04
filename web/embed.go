package webstatic

import "embed"

// FS contains the static reading page (index.html and js/).
//
//go:embed index.html js
var FS embed.FS
