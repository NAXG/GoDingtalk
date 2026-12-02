// Package cli 实现命令行下载流程。
package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/super-cmd/godingtalk/internal/config"
	"github.com/super-cmd/godingtalk/internal/console"
	"github.com/super-cmd/godingtalk/internal/cookies"
	"github.com/super-cmd/godingtalk/internal/downloader"
	"github.com/super-cmd/godingtalk/internal/gui"
	"github.com/super-cmd/godingtalk/internal/platform"
	"github.com/super-cmd/godingtalk/internal/version"
)

// Main 是程序入口，负责参数解析、GUI 分派与命令行下载流程。
func Main() {
	if os.Getenv("GODINGTALK_NO_CONSOLE") != "1" {
		fmt.Println("  _______   _______   _______   _______   _______   _______ ")
		fmt.Println(" |       | |       | |   _   | |   _   | |   _   | |   _   |")
		fmt.Println(" |   Go  | |  Ding | |  | |  | |  | |  | |  | |  | |  | |  |")
		fmt.Println(" |       | |  talk | |  |_|  | |  |_|  | |  |_|  | |  |_|  |")
		fmt.Println(" |_______| |_______| |_______| |_______| |_______| |_______|")
	}

	// 判断系统类型
	fmt.Printf("当前系统:")
	switch runtime.GOOS {
	case "windows":
		fmt.Println("Windows")
	case "linux":
		fmt.Println("Linux")
	case "darwin":
		fmt.Println("macOS")
	default:
		fmt.Println("Others")
	}

	// 命令行参数
	versionFlag := flag.Bool("version", false, "显示版本号")
	configFile := flag.String("config", "", "配置文件路径")
	loginFlag := flag.Bool("login", false, "强制重新登录获取Cookies")
	urlFlag := flag.String("url", "", "需要下载的回放URL，格式为 -url \"https://n.dingtalk.com/dingding/live-room/index.html?roomId=XXXX&liveUuid=XXXX\"")
	urlFile := flag.String("urlFile", "", "包含需要下载的回放URL的文件路径，格式为 -urlFile \"/path/to/file\"")
	thread := flag.Int("thread", 0, "下载线程数 (默认: 10)")
	saveDir := flag.String("saveDir", "", "视频保存目录 (默认: video/)")
	videoListFile := flag.String("videoList", "", "视频列表文件路径，格式为 -videoList \"/path/to/video_list.txt\"")
	httpTimeout := flag.Int("httpTimeout", 0, "HTTP超时时间，单位秒 (默认: 30)")
	chromeTimeout := flag.Int("chromeTimeout", 0, "Chrome登录超时时间，单位分钟 (默认: 20)")
	chromePath := flag.String("chromePath", "", "Chrome可执行文件路径，用于指定特定的Chrome/Chromium位置")
	cookiesFile := flag.String("cookies", "", "Cookies文件路径")

	// 非 GUI 模式下确保命令行程序有可用的控制台输出。
	// Windows 下无参数双击直接进入 GUI；带参数时保持原命令行模式。
	winGUIMode := runtime.GOOS == "windows" && len(os.Args) == 1
	if !winGUIMode {
		console.Ensure()
	}
	flag.CommandLine.SetOutput(os.Stderr)
	flag.Parse()

	// 显示版本号
	if *versionFlag {
		fmt.Printf("GoDingtalk %s\n", version.Version)
		os.Exit(0)
	}

	if winGUIMode {
		if err := gui.Run(""); err != nil {
			fmt.Printf("错误: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// 加载配置文件
	cfg, err := config.Load(*configFile)
	if err != nil {
		fmt.Printf("警告: 加载配置文件失败: %v，使用默认配置\n", err)
		cfg = config.Default()
	}

	// 命令行参数覆盖配置文件
	if *thread <= 0 {
		*thread = cfg.ThreadCount
	}
	if *saveDir == "" {
		*saveDir = cfg.SaveDirectory
	}
	if *httpTimeout > 0 {
		cfg.HTTPTimeout = *httpTimeout
	}
	if *chromeTimeout > 0 {
		cfg.ChromeTimeout = *chromeTimeout
	}
	if *chromePath != "" {
		cfg.ChromePath = *chromePath
	}
	if *cookiesFile != "" {
		cfg.CookiesFile = *cookiesFile
	}

	normalizedCookies := platform.NormalizeForRuntime(cfg.CookiesFile)
	if normalizedCookies != cfg.CookiesFile {
		fmt.Printf("Cookies文件路径已转换: %s → %s\n", cfg.CookiesFile, normalizedCookies)
		cfg.CookiesFile = normalizedCookies
	}

	normalizedSaveDir := platform.NormalizeForRuntime(*saveDir)
	if normalizedSaveDir != *saveDir {
		fmt.Printf("保存目录路径已转换: %s → %s\n", *saveDir, normalizedSaveDir)
		*saveDir = normalizedSaveDir
	}

	// 初始化全局 HTTP 客户端，并注入到下载器子包，
	// 使 -httpTimeout 配置对实际的 ts 分片下载同样生效
	initHTTPClient(cfg.HTTPTimeout)
	downloader.SetHTTPClient(httpClient)

	// 参数验证
	if *urlFlag == "" && *urlFile == "" && !*loginFlag {
		fmt.Println("错误: 未提供 URL 或 URL 文件路径")
		flag.Usage()
		os.Exit(1)
	}

	if *thread <= 0 || *thread > 100 {
		fmt.Println("错误: 线程数必须在 1-100 之间")
		os.Exit(1)
	}

	// 规范化保存目录路径
	*saveDir = filepath.Clean(*saveDir) + string(filepath.Separator)

	// 检查cookies是否有效，无效则重新登录
	if *loginFlag || !cookies.Valid(cfg.CookiesFile) {
		if *loginFlag {
			fmt.Println("强制重新登录...")
		} else {
			fmt.Println("Cookies无效或不存在，需要重新登录...")
		}
		if err := startChrome(cfg); err != nil {
			fmt.Printf("错误: 获取Cookies失败: %v\n", err)
			os.Exit(1)
		}
	} else {
		fmt.Println("使用现有Cookies...")
	}

	// 仅登录模式：只登录不下载
	if *urlFlag == "" && *urlFile == "" {
		fmt.Println("\n登录完成！")
		os.Exit(0)
	}

	// 下载流程依赖 ffmpeg 做格式转换，提前检查是否可用
	if err := checkFFmpegAvailable(); err != nil {
		fmt.Printf("错误: %v\n", err)
		os.Exit(1)
	}

	// 创建视频列表文件（在下载前创建）
	var fileExt string
	if *videoListFile != "" {
		fileExt = strings.ToLower(filepath.Ext(*videoListFile))
		if err := createVideoListFile(*videoListFile, fileExt); err != nil {
			fmt.Printf("\n警告: 创建视频列表文件失败: %v\n", err)
		} else {
			fmt.Printf("视频列表文件已创建: %s (格式: %s)\n", *videoListFile, fileExt)
		}
	}

	// 处理URL
	if *urlFlag != "" {
		_, _, err = processURL(*urlFlag, *saveDir, *thread, cfg, *videoListFile, fileExt, 1)
	} else if *urlFile != "" {
		_, err = processURLFromFile(*urlFile, *saveDir, *thread, cfg, *videoListFile, fileExt)
	}

	if err != nil {
		fmt.Printf("\n错误: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n所有任务完成！")
}
