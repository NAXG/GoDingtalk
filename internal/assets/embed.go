// Package assets 提供编译期嵌入的图标与 manifest 资源。
package assets

import _ "embed"

// IconPNG 应用窗口图标（1024x1024 透明背景 PNG）。
//
//go:embed app-icon.png
var IconPNG []byte
