//go:build windows && !noembeddedffmpeg

package cli

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// embeddedFFmpeg 内嵌的 ffmpeg 可执行文件（Windows 构建默认包含）。
//
//go:embed assets/ffmpeg.exe
var embeddedFFmpeg []byte

var (
	embeddedFFmpegOnce sync.Once
	embeddedFFmpegPath string
	embeddedFFmpegErr  error
)

// extractEmbeddedFFmpeg 将内嵌的 ffmpeg 释放到用户缓存目录，并返回可执行文件路径。
// 文件名包含内容哈希，同一版本只会写入一次。
func extractEmbeddedFFmpeg() (string, error) {
	embeddedFFmpegOnce.Do(func() {
		embeddedFFmpegPath, embeddedFFmpegErr = writeEmbeddedFFmpeg()
	})
	return embeddedFFmpegPath, embeddedFFmpegErr
}

func writeEmbeddedFFmpeg() (string, error) {
	if len(embeddedFFmpeg) == 0 {
		return "", fmt.Errorf("当前构建未内嵌 ffmpeg")
	}

	sum := sha256.Sum256(embeddedFFmpeg)
	name := "ffmpeg-" + hex.EncodeToString(sum[:8]) + ".exe"

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	dir := filepath.Join(cacheDir, "GoDingtalk", "bin")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("创建 ffmpeg 缓存目录失败: %w", err)
	}

	path := filepath.Join(dir, name)
	if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() && info.Size() == int64(len(embeddedFFmpeg)) {
		return path, nil
	}

	tmp, err := os.CreateTemp(dir, ".ffmpeg-*.tmp")
	if err != nil {
		return "", fmt.Errorf("创建 ffmpeg 临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(embeddedFFmpeg); err != nil {
		tmp.Close()
		return "", fmt.Errorf("写入 ffmpeg 失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("写入 ffmpeg 失败: %w", err)
	}

	// Windows 下 os.Rename 不能覆盖已存在的文件
	_ = os.Remove(path)
	if err := os.Rename(tmpName, path); err != nil {
		return "", fmt.Errorf("保存 ffmpeg 失败: %w", err)
	}

	return path, nil
}
