// Package config 负责应用配置的定义、加载与保存。
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config 配置文件结构。
type Config struct {
	// 下载线程数
	ThreadCount int `json:"thread_count"`
	// 视频保存目录
	SaveDirectory string `json:"save_directory"`
	// Cookies 文件路径
	CookiesFile string `json:"cookies_file"`
	// Chrome 可执行文件路径
	ChromePath string `json:"chrome_path"`
	// Chrome 超时时间（分钟）
	ChromeTimeout int `json:"chrome_timeout"`
	// HTTP 超时时间（秒）
	HTTPTimeout int `json:"http_timeout"`
}

// Dir 获取配置文件夹路径，目录不存在时自动创建。
func Dir() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	configDir := filepath.Join(filepath.Dir(exePath), ".goDingtalkConfig")

	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", err
	}

	return configDir, nil
}

// Default 返回默认配置。
func Default() *Config {
	configDir, err := Dir()
	if err != nil {
		// 如果获取配置文件夹失败，使用当前目录
		configDir = "."
	}

	return &Config{
		ThreadCount:   10,
		SaveDirectory: "video/",
		CookiesFile:   filepath.Join(configDir, "cookies.json"),
		ChromePath:    "",
		ChromeTimeout: 20,
		HTTPTimeout:   30,
	}
}

// Load 从文件加载配置。文件不存在时创建默认配置文件并返回默认配置。
func Load(path string) (*Config, error) {
	// 如果未指定路径，使用配置文件夹中的默认配置文件
	if path == "" || path == "config.json" {
		configDir, err := Dir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(configDir, "config.json")
	}

	// 检查文件是否存在
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// 文件不存在，创建默认配置文件
		cfg := Default()
		if saveErr := Save(path, cfg); saveErr != nil {
			// 保存失败不影响程序运行，只是提示
			return cfg, nil
		}
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Save 保存配置到文件。
func Save(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
