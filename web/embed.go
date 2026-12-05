package web

import "embed"

// assets 内嵌全部前端资源，保证单进程部署时页面与 API 同源。
//
//go:embed index.html styles.css favicon.svg js
var assets embed.FS

// Assets 返回内嵌文件系统根（包含 index.html / styles.css / js/）。
func Assets() embed.FS {
	return assets
}
