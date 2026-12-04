//go:build !windows || noembeddedffmpeg

package cli

import "fmt"

// extractEmbeddedFFmpeg 在未内嵌 ffmpeg 的构建中始终返回错误。
func extractEmbeddedFFmpeg() (string, error) {
	return "", fmt.Errorf("当前构建未内嵌 ffmpeg")
}
