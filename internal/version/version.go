// Package version 提供应用程序版本信息。
//
// 版本号可在构建时通过 -ldflags 注入：
//
//	go build -ldflags "-X github.com/super-cmd/godingtalk/internal/version.Version=v1.0.0" ./cmd/godingtalk
package version

// Version 程序版本号，默认值为 dev，发布构建时由 -ldflags 注入。
var Version = "dev"
