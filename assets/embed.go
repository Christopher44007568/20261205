package assets

import "embed"

// FS 内置本地布局、键位、保留键与多语言数据；
// 磁盘上存在同名文件时优先读磁盘，embed 仅作为缺失时的本地兜底。
//
//go:embed all:data
var FS embed.FS
