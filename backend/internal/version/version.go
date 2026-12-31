// Package version 保存应用版本号。
// 构建时通过 -ldflags "-X fundapp/internal/version.Version=v1.0.0" 注入；
// 未注入时为 "dev"。在线更新的版本比较以此为准。
package version

// Version 当前版本号（如 v1.0.0）。
var Version = "dev"
