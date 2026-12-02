package cookies

import (
	"os"
	"testing"
)

func TestValid(t *testing.T) {
	// 创建临时目录用于测试
	tmpDir, err := os.MkdirTemp("", "cookies_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	cookiesFile := tmpDir + "/cookies.json"

	// 测试不存在的 cookies 文件
	if Valid(cookiesFile) {
		t.Errorf("Valid() = true for non-existent file, want false")
	}

	// 测试有效的 cookies 文件
	validCookies := `{"LV_PC_SESSION": "test_session_value"}`
	if err := os.WriteFile(cookiesFile, []byte(validCookies), 0600); err != nil {
		t.Fatal(err)
	}

	if !Valid(cookiesFile) {
		t.Errorf("Valid() = false for valid cookies, want true")
	}

	// 测试无效的 cookies 文件（缺少 LV_PC_SESSION）
	invalidCookies := `{"OTHER_COOKIE": "value"}`
	if err := os.WriteFile(cookiesFile, []byte(invalidCookies), 0600); err != nil {
		t.Fatal(err)
	}

	if Valid(cookiesFile) {
		t.Errorf("Valid() = true for invalid cookies, want false")
	}
}
