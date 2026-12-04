// Package cookies 提供 Cookies 文件的有效性校验。
package cookies

import (
	"encoding/json"
	"os"
)

// Valid 检查 Cookies 文件是否存在、可解析，且包含关键 Cookie。
func Valid(cookiesFile string) bool {
	if _, err := os.Stat(cookiesFile); os.IsNotExist(err) {
		return false
	}

	jsonCookies, err := os.ReadFile(cookiesFile)
	if err != nil {
		return false
	}

	var values map[string]string
	if err := json.Unmarshal(jsonCookies, &values); err != nil {
		return false
	}

	// 检查关键 cookie 是否存在
	if _, ok := values["LV_PC_SESSION"]; !ok {
		return false
	}

	return true
}
