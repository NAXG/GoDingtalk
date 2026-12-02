# 钉钉回放视频下载工具

下载钉钉直播回放视频，支持多线程下载、加密视频解密、批量下载，自动转换为 MP4 格式。

保存的文件按「标题_发布时间」命名（如 `周会_20250101_080000.mp4`），降低同名视频覆盖风险；接口未返回发布时间时仍只使用标题。

## 前提条件

- **FFmpeg** (用于视频格式转换，程序在下载前会自动检查是否可用)
- **Google Chrome** (用于自动登录获取 Cookies)

## 安装

### 直接下载

从 [GitHub Releases](https://github.com/NAXG/GoDingtalk/releases) 下载对应平台的可执行文件。

Windows 只提供一个可执行文件：

- 双击：打开 GUI，无控制台窗口
- 带参数运行：按原命令行参数执行（如 `-url` / `-urlFile`）

### 从源码构建

```bash
git clone https://github.com/NAXG/GoDingtalk.git
cd GoDingtalk

# Windows（双击 GUI，带参数走 CLI，无控制台窗口）
go build -ldflags "-H windowsgui" -o GoDingtalk.exe ./cmd/godingtalk

# macOS / Linux
go build -o GoDingtalk ./cmd/godingtalk
```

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
│   ├── cli/               # 命令行下载流程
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

## 许可证

MIT License
