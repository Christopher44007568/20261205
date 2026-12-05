package web

import "embed"

// Assets holds the dependency-free browser application served by the local
// flow designer shell. Keeping the assets embedded makes the binary portable.
//
//go:embed index.html css js
var Assets embed.FS
