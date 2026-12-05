package httpx

import "embed"

//go:embed all:web
var webFS embed.FS

// EmbeddedWeb exposes the client assets embedded alongside the server.
func EmbeddedWeb() embed.FS {
	return webFS
}
