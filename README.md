<p align="center">
  <img src="internal/assets/app-icon.png" width="112" alt="GoDingtalk 图标">
</p>

<h1 align="center">GoDingtalk</h1>

<p align="center">钉钉直播回放下载工具 · Windows 原生 GUI + 跨平台 CLI</p>

<p align="center">
  <img alt="Go Version" src="https://img.shields.io/github/go-mod/go-version/super-cmd/GoDingtalk?label=Go&logo=go">
  <img alt="Version" src="https://img.shields.io/badge/version-v2.5.2-blue">
  <img alt="Platform" src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-lightgrey">
  <img alt="License" src="https://img.shields.io/badge/license-MIT-green">
  <a href="https://github.com/super-cmd/GoDingtalk/stargazers"><img alt="GitHub Stars" src="https://img.shields.io/github/stars/super-cmd/GoDingtalk?style=social"></a>
</p>

下载钉钉直播回放视频，支持多线程下载、加密视频解密、批量下载，自动转换为 MP4 格式。

- **Windows**：单文件 GUI，内嵌 FFmpeg，双击即用，无控制台窗口
- **macOS / Linux**：命令行运行，支持 WSL 路径与 Windows 版 Chrome
- 保存的文件按「标题_发布时间」命名（如 `周会_20250101_080000.mp4`），降低同名视频覆盖风险；接口未返回发布时间时仍只使用标题

## 前提条件

- **Windows**：无额外依赖，发布版已内嵌 FFmpeg（首次转换时会释放到用户缓存目录）
- **macOS / Linux**：需要安装 FFmpeg
- **Google Chrome** (用于自动登录获取 Cookies)

## 安装

### 直接下载

从 [GitHub Releases](https://github.com/super-cmd/GoDingtalk/releases) 下载对应平台的可执行文件。

Windows 只提供一个可执行文件（已内嵌 FFmpeg，无需额外依赖；首次转换时会释放 ffmpeg 到 `%LOCALAPPDATA%\GoDingtalk\bin`）：

- 双击：打开 GUI，无控制台窗口
- 带参数运行：按原命令行参数执行（如 `-url` / `-urlFile`）

### 从源码构建

```bash
git clone https://github.com/super-cmd/GoDingtalk.git
cd GoDingtalk

# Windows（双击 GUI，带参数走 CLI，无控制台窗口）
# 构建前请准备 internal/cli/assets/ffmpeg.exe，构建时会被内嵌到可执行文件
go build -ldflags "-H windowsgui" -o GoDingtalk.exe ./cmd/godingtalk

# 不内嵌 ffmpeg（运行时使用 PATH 或程序目录中的 ffmpeg）
go build -tags noembeddedffmpeg -ldflags "-H windowsgui" -o GoDingtalk.exe ./cmd/godingtalk

# macOS / Linux
go build -o GoDingtalk ./cmd/godingtalk
```

没有 `internal/cli/assets/ffmpeg.exe` 时，可用 `go test -tags noembeddedffmpeg ./...` 运行测试。

构建全部平台产物（Windows / macOS / Linux）：

```bash
bash scripts/build.sh v2.5.2
```

## 项目结构

```text
.
├── cmd/godingtalk/        # 程序入口（单二进制：双击 GUI / 带参数走 CLI）
├── internal/
│   ├── assets/            # 嵌入的图标与 manifest 资源
│   ├── cli/               # 命令行下载流程（含内嵌 ffmpeg 资源）
│   ├── config/            # 配置加载与保存
│   ├── console/           # Windows 控制台初始化
│   ├── cookies/           # Cookies 有效性校验
│   ├── downloader/        # M3U8 下载器
│   ├── gui/               # Windows 原生图形界面
│   ├── platform/          # 跨平台 / WSL 路径处理
│   └── version/           # 版本号
├── configs/               # 配置示例
├── scripts/               # 构建脚本
└── .github/workflows/     # Release 工作流
```

## 使用方式

### 图形界面（Windows）

直接双击 `GoDingtalk.exe` 即可，不需要额外参数。

界面支持：登录钉钉、单个/批量回放 URL 队列、保存目录与线程配置、实时日志与进度、失败重试、停止任务、下载历史。

> GUI 使用 Windows 原生控件（walk），仅 Windows 可用；其他平台仍使用下面的命令行方式。双击启动 GUI 不弹出控制台窗口，带参数运行时按命令行模式执行。
>
> Windows 需要 `internal/assets/gui.manifest` 生成的原生资源 `rsrc_windows_*.syso`，仓库已包含。修改 manifest 或图标后可用下面的命令重新生成：
>
> ```bash
> rsrc -manifest internal/assets/gui.manifest -ico internal/assets/app.ico -arch amd64 -o cmd/godingtalk/rsrc_windows_amd64.syso
> rsrc -manifest internal/assets/gui.manifest -ico internal/assets/app.ico -arch arm64 -o cmd/godingtalk/rsrc_windows_arm64.syso
> ```

### 下载单个视频

```bash
# macOS / Linux
./GoDingtalk -url="https://n.dingtalk.com/dingding/live-room/index.html?roomId=XXXX&liveUuid=XXXX"

# Windows
./GoDingtalk.exe -url="https://n.dingtalk.com/dingding/live-room/index.html?roomId=XXXX&liveUuid=XXXX"
```

### 指定 Chrome 路径

如果系统安装了多个 Chrome 版本，或 Chrome 不在标准路径：

```bash
# macOS
./GoDingtalk -url="..." -chromePath="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"

# Windows
./GoDingtalk.exe -url="..." -chromePath="C:\Program Files\Google\Chrome\Application\chrome.exe"

# WSL (指定 Windows 版 Chrome)
./GoDingtalk -url="..." -chromePath="/mnt/c/Program Files/Google/Chrome/Application/chrome.exe"
```

### 批量下载

创建文本文件（如 `urls.txt`），每行一个 URL（`#` 开头的行会被忽略）：

```bash
# macOS / Linux
./GoDingtalk -urlFile="urls.txt"

# Windows CLI
./GoDingtalk.exe -urlFile="urls.txt"
```

### 全部参数

```bash
./GoDingtalk -h          # macOS / Linux
./GoDingtalk.exe -h  # Windows
```

| 参数 | 说明 | 默认值 |
|------|------|--------|
| `-url` | 回放 URL | |
| `-urlFile` | 包含回放 URL 的文件路径 | |
| `-thread` | 下载线程数 | 10 |
| `-saveDir` | 视频保存目录 | video/ |
| `-videoList` | 视频列表文件路径，记录已下载的视频标题 | |
| `-config` | 配置文件路径 | |
| `-login` | 强制重新登录获取 Cookies | |
| `-cookies` | Cookies 文件路径 | |
| `-httpTimeout` | HTTP 超时时间（秒，作用于全部请求含分片下载） | 30 |
| `-chromeTimeout` | Chrome 登录超时时间（分钟） | 20 |
| `-chromePath` | Chrome/Chromium 可执行文件路径 | 自动查找 |
| `-version` | 显示版本号 | |

### 配置文件

首次运行时会在可执行文件同级目录的 `.goDingtalkConfig/` 下自动生成 `config.json`（示例见 `configs/config.example.json`）：

```json
{
  "thread_count": 10,
  "save_directory": "video/",
  "cookies_file": ".goDingtalkConfig/cookies.json",
  "chrome_path": "",
  "chrome_timeout": 20,
  "http_timeout": 30
}
```

命令行参数优先级高于配置文件。

## 免责声明

本工具仅供学习和研究目的。下载的视频仅供个人学习使用，请勿传播或用于商业用途。

## 参考

- M3U8 下载器: https://gitee.com/edmund-shelby/m3u8-downloader
- FFmpeg: https://ffmpeg.org/
- FFmpeg Windows 构建（CI 内嵌使用）: https://github.com/BtbN/FFmpeg-Builds

## Star 历史

[![Star History Chart](https://api.star-history.com/svg?repos=super-cmd/GoDingtalk&type=Date)](https://star-history.com/#super-cmd/GoDingtalk&Date)

## 许可证

MIT License

Windows 发布版内嵌的 FFmpeg 遵循其自身许可证（CI 使用 BtbN FFmpeg-Builds 的 GPL 版本）。
