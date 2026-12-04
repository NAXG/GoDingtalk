package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()

	if cfg == nil {
		t.Fatal("Default() returned nil")
	}

	if cfg.ThreadCount != 10 {
		t.Errorf("Default ThreadCount = %d, want 10", cfg.ThreadCount)
	}

	if cfg.SaveDirectory != "video/" {
		t.Errorf("Default SaveDirectory = %s, want video/", cfg.SaveDirectory)
	}

	if !strings.HasSuffix(cfg.CookiesFile, "cookies.json") {
		t.Errorf("Default CookiesFile = %s, should end with cookies.json", cfg.CookiesFile)
	}

	if cfg.ChromeTimeout != 20 {
		t.Errorf("Default ChromeTimeout = %d, want 20", cfg.ChromeTimeout)
	}

	if cfg.HTTPTimeout != 30 {
		t.Errorf("Default HTTPTimeout = %d, want 30", cfg.HTTPTimeout)
	}
}

func TestLoad(t *testing.T) {
	// 测试加载不存在的配置文件，应该返回默认配置
	cfg, err := Load(filepath.Join(t.TempDir(), "non_existent_config.json"))
	if err != nil {
		t.Errorf("Load() error = %v", err)
	}

	if cfg.ThreadCount != 10 {
		t.Errorf("Load() for non-existent file should return default config")
	}

	// 创建临时配置文件
	tmpFile, err := os.CreateTemp("", "config_test_*.json")
	if err != nil {
		t.Fatal(err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	// 写入测试配置
	testConfig := `{
  "thread_count": 15,
  "save_directory": "downloads/",
  "cookies_file": "test_cookies.json",
  "chrome_timeout": 30,
  "http_timeout": 60
}`
	if _, err := tmpFile.WriteString(testConfig); err != nil {
		t.Fatal(err)
	}
	tmpFile.Close()

	// 测试加载有效的配置文件
	cfg, err = Load(tmpPath)
	if err != nil {
		t.Errorf("Load() error = %v", err)
	}

	if cfg.ThreadCount != 15 {
		t.Errorf("Load() ThreadCount = %d, want 15", cfg.ThreadCount)
	}

	if cfg.SaveDirectory != "downloads/" {
		t.Errorf("Load() SaveDirectory = %s, want downloads/", cfg.SaveDirectory)
	}

	if cfg.CookiesFile != "test_cookies.json" {
		t.Errorf("Load() CookiesFile = %s, want test_cookies.json", cfg.CookiesFile)
	}

	if cfg.ChromeTimeout != 30 {
		t.Errorf("Load() ChromeTimeout = %d, want 30", cfg.ChromeTimeout)
	}

	if cfg.HTTPTimeout != 60 {
		t.Errorf("Load() HTTPTimeout = %d, want 60", cfg.HTTPTimeout)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "config_invalid_*.json")
	if err != nil {
		t.Fatal(err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.WriteString(`{"thread_count":`); err != nil {
		t.Fatal(err)
	}
	if err := tmpFile.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(tmpPath); err == nil {
		t.Fatal("Load() error = nil, want non-nil for invalid JSON")
	}
}

func TestLoadPartialUsesDefaults(t *testing.T) {
	tmpFile, err := os.CreateTemp("", "config_partial_*.json")
	if err != nil {
		t.Fatal(err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	if _, err := tmpFile.WriteString(`{"thread_count":12}`); err != nil {
		t.Fatal(err)
	}
	if err := tmpFile.Close(); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(tmpPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.ThreadCount != 12 {
		t.Fatalf("Load() ThreadCount = %d, want 12", cfg.ThreadCount)
	}
	if cfg.SaveDirectory != "video/" {
		t.Fatalf("Load() SaveDirectory = %q, want %q", cfg.SaveDirectory, "video/")
	}
	if cfg.ChromeTimeout != 20 || cfg.HTTPTimeout != 30 {
		t.Fatalf("Load() defaults not preserved: %+v", cfg)
	}
}

func TestSave(t *testing.T) {
	// 创建临时文件路径
	tmpFile, err := os.CreateTemp("", "config_save_test_*.json")
	if err != nil {
		t.Fatal(err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	os.Remove(tmpPath) // 删除临时文件，让 Save 创建它
	defer os.Remove(tmpPath)

	testConfig := &Config{
		ThreadCount:   25,
		SaveDirectory: "test_videos/",
		CookiesFile:   "test.json",
		ChromeTimeout: 40,
		HTTPTimeout:   120,
	}

	if err := Save(tmpPath, testConfig); err != nil {
		t.Errorf("Save() error = %v", err)
	}

	loadedConfig, err := Load(tmpPath)
	if err != nil {
		t.Errorf("Load() after Save() error = %v", err)
	}

	if loadedConfig.ThreadCount != testConfig.ThreadCount {
		t.Errorf("Saved ThreadCount = %d, want %d", loadedConfig.ThreadCount, testConfig.ThreadCount)
	}

	if loadedConfig.SaveDirectory != testConfig.SaveDirectory {
		t.Errorf("Saved SaveDirectory = %s, want %s", loadedConfig.SaveDirectory, testConfig.SaveDirectory)
	}

	if loadedConfig.CookiesFile != testConfig.CookiesFile {
		t.Errorf("Saved CookiesFile = %s, want %s", loadedConfig.CookiesFile, testConfig.CookiesFile)
	}
}
