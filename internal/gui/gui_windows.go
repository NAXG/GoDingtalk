//go:build windows

package gui

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/super-cmd/godingtalk/internal/assets"
	"github.com/super-cmd/godingtalk/internal/config"
	"github.com/super-cmd/godingtalk/internal/cookies"
	"github.com/super-cmd/godingtalk/internal/platform"
)

const (
	guiStatusWaiting    = "等待"
	guiStatusRunning    = "下载中"
	guiStatusConverting = "转换中"
	guiStatusDone       = "完成"
	guiStatusFailed     = "失败"
	guiStatusStopped    = "已停止"

	guiCreateNoWindow = 0x08000000
)

var (
	guiANSIRe     = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	guiProgressRe = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)%`)
)

// guiQueueItem 下载队列中的一条回放任务。
type guiQueueItem struct {
	URL             string
	Title           string
	Name            string
	Status          string
	Progress        int
	Err             string
	StartedAt       time.Time
	FinishedAt      time.Time
	lastLogProgress int
	lastUIProgress  int
	lastUITime      time.Time
	historyRecorded bool
}

func (it *guiQueueItem) displayName() string {
	if it.Title != "" {
		return it.Title
	}
	if it.Name != "" {
		return it.Name
	}
	return it.URL
}

// guiHistoryItem 已完成的下载记录。
type guiHistoryItem struct {
	Time     string `json:"time"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	URL      string `json:"url"`
	SavePath string `json:"save_path"`
	Err      string `json:"error,omitempty"`
}

// guiQueueModel 队列表格模型。
type guiQueueModel struct {
	walk.TableModelBase
	items []*guiQueueItem
}

func (m *guiQueueModel) RowCount() int { return len(m.items) }

func (m *guiQueueModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.items) {
		return ""
	}
	it := m.items[row]
	switch col {
	case 0:
		if it.Title != "" {
			return it.Title
		}
		return "-"
	case 1:
		return it.URL
	case 2:
		return it.Status
	case 3:
		return fmt.Sprintf("%d%%", it.Progress)
	case 4:
		return it.Err
	}
	return ""
}

// guiHistoryModel 历史记录表格模型。
type guiHistoryModel struct {
	walk.TableModelBase
	items []guiHistoryItem
}

func (m *guiHistoryModel) RowCount() int { return len(m.items) }

func (m *guiHistoryModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.items) {
		return ""
	}
	it := m.items[row]
	switch col {
	case 0:
		return it.Time
	case 1:
		return it.Title
	case 2:
		return it.Status
	case 3:
		return it.URL
	case 4:
		return it.SavePath
	}
	return ""
}

// guiApp 图形界面状态。
type guiApp struct {
	mw *walk.MainWindow

	cookieStatus *walk.Label
	loginBtn     *walk.PushButton
	refreshBtn   *walk.PushButton
	footer       *walk.Label
	titleLabel   *walk.Label

	urlEdit       *walk.TextEdit
	addBtn        *walk.PushButton
	importBtn     *walk.PushButton
	clearQueueBtn *walk.PushButton

	queueTable *walk.TableView
	queueModel *guiQueueModel

	startBtn   *walk.PushButton
	stopBtn    *walk.PushButton
	retryBtn   *walk.PushButton
	removeBtn  *walk.PushButton
	openDirBtn *walk.PushButton

	currentLabel *walk.Label
	progressBar  *walk.ProgressBar
	logEdit      *walk.TextEdit

	saveDirEdit       *walk.LineEdit
	threadEdit        *walk.NumberEdit
	httpTimeoutEdit   *walk.NumberEdit
	chromeTimeoutEdit *walk.NumberEdit
	chromePathEdit    *walk.LineEdit
	cookiesEdit       *walk.LineEdit
	saveConfigBtn     *walk.PushButton

	historyTable    *walk.TableView
	historyModel    *guiHistoryModel
	clearHistoryBtn *walk.PushButton

	config      *config.Config
	configPath  string
	historyPath string
	exePath     string

	mu            sync.Mutex
	queue         []*guiQueueItem
	history       []guiHistoryItem
	running       bool
	stopRequested bool
	currentCmd    *exec.Cmd
	currentPID    int

	currentText       string
	logBuf            strings.Builder
	pendingLog        strings.Builder
	logFlushScheduled bool
}

// Run 启动 Windows 原生图形界面。
func Run(configPath string) error {
	hideConsole()
	app := &guiApp{}
	if err := app.init(configPath); err != nil {
		return err
	}
	app.mw.Show()

	// 历史表在窗口显示后刷新一次，避免预加载数据在 TableView 初始化前丢失。
	go func() {
		time.Sleep(200 * time.Millisecond)
		app.mw.Synchronize(func() {
			app.historyModel.PublishRowsReset()
		})
	}()

	app.mw.Run()
	return nil
}

func (a *guiApp) init(configPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法定位程序路径: %w", err)
	}
	a.exePath = exe
	a.configPath = resolveConfigPath(configPath)
	a.historyPath = filepath.Join(filepath.Dir(a.configPath), "gui_history.json")

	cfg, err := config.Load(configPath)
	if err != nil {
		cfg = config.Default()
	}
	a.config = cfg
	a.config.SaveDirectory = platform.NormalizeForRuntime(a.config.SaveDirectory)
	a.config.CookiesFile = platform.NormalizeForRuntime(a.config.CookiesFile)
	a.config.ChromePath = platform.NormalizeForRuntime(a.config.ChromePath)

	a.queue = []*guiQueueItem{}
	a.loadHistory()
	return a.buildUI()
}

func (a *guiApp) buildUI() error {
	mw, err := walk.NewMainWindow()
	if err != nil {
		return err
	}
	a.mw = mw
	if icon := loadAppIcon(); icon != nil {
		_ = mw.SetIcon(icon)
	}
	_ = mw.SetTitle("GoDingtalk - 钉钉回放下载器")
	_ = mw.SetSize(walk.Size{Width: 1180, Height: 860})
	_ = mw.SetMinMaxSize(walk.Size{Width: 1000, Height: 700}, walk.Size{})
	// 注意：不要对主窗口启用 WS_EX_COMPOSITED（SetDoubleBuffering），
	// 否则 TableView/SysListView 表头会被反复擦除重绘，出现持续闪烁。

	mainLayout := walk.NewVBoxLayout()
	mainLayout.SetMargins(walk.Margins{HNear: 12, VNear: 12, HFar: 12, VFar: 12})
	mainLayout.SetSpacing(8)
	_ = mw.SetLayout(mainLayout)

	// 顶部标题与登录状态
	header := mustComposite(mw)
	headerLayout := walk.NewHBoxLayout()
	headerLayout.SetSpacing(12)
	_ = header.SetLayout(headerLayout)

	titleBox := mustComposite(header)
	titleLayout := walk.NewVBoxLayout()
	titleLayout.SetSpacing(0)
	_ = titleBox.SetLayout(titleLayout)
	a.titleLabel = mustLabel(titleBox, "GoDingtalk")
	a.titleLabel.SetTextColor(walk.RGB(24, 90, 170))
	subtitle := mustLabel(titleBox, "钉钉直播回放下载器")
	subtitle.SetTextColor(walk.RGB(110, 110, 110))
	headerLayout.SetStretchFactor(titleBox, 1)

	a.cookieStatus = mustLabel(header, "Cookies: 检查中...")
	_ = a.cookieStatus.SetMinMaxSize(walk.Size{Width: 180, Height: 0}, walk.Size{Width: 180, Height: 0})
	a.loginBtn = mustButton(header, "登录钉钉")
	a.refreshBtn = mustButton(header, "刷新状态")
	_ = a.loginBtn.SetMinMaxSize(walk.Size{Width: 100, Height: 0}, walk.Size{Width: 100, Height: 0})
	_ = a.refreshBtn.SetMinMaxSize(walk.Size{Width: 100, Height: 0}, walk.Size{Width: 100, Height: 0})
	headerLayout.SetStretchFactor(a.loginBtn, 0)
	headerLayout.SetStretchFactor(a.refreshBtn, 0)

	// 主标签页
	tabs := mustTabWidget(mw)
	downloadPage := mustTabPage("下载")
	if err := tabs.Pages().Add(downloadPage); err != nil {
		return err
	}
	settingsPage := mustTabPage("设置")
	if err := tabs.Pages().Add(settingsPage); err != nil {
		return err
	}
	historyPage := mustTabPage("历史")
	if err := tabs.Pages().Add(historyPage); err != nil {
		return err
	}

	if err := a.buildDownloadPage(downloadPage); err != nil {
		return err
	}
	if err := a.buildSettingsPage(settingsPage); err != nil {
		return err
	}
	if err := a.buildHistoryPage(historyPage); err != nil {
		return err
	}

	a.footer = mustLabel(mw, "就绪")
	a.footer.SetTextColor(walk.RGB(105, 105, 105))
	mainLayout.SetStretchFactor(tabs, 1)

	a.applyFonts()
	a.bindEvents()
	a.refreshCookieStatus()
	a.appendLogUI("就绪。单击“登录钉钉”获取 Cookies，或直接添加回放 URL。")
	return nil
}

func (a *guiApp) applyFonts() {
	base, err := walk.NewFont("Microsoft YaHei UI", 9, 0)
	if err == nil {
		a.mw.SetFont(base)
		a.mw.ForEachDescendant(func(w walk.Widget) bool {
			w.SetFont(base)
			return true
		})
	}
	if titleFont, err := walk.NewFont("Microsoft YaHei UI", 16, walk.FontBold); err == nil {
		a.titleLabel.SetFont(titleFont)
	}
	if bold, err := walk.NewFont("Microsoft YaHei UI", 9, walk.FontBold); err == nil {
		a.startBtn.SetFont(bold)
	}
}

func (a *guiApp) buildDownloadPage(page *walk.TabPage) error {
	vbox := walk.NewVBoxLayout()
	vbox.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	vbox.SetSpacing(8)
	_ = page.SetLayout(vbox)

	// 回放地址
	urlGroup := mustGroupBox(page, "回放地址")
	urlLayout := walk.NewVBoxLayout()
	urlLayout.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	urlLayout.SetSpacing(6)
	_ = urlGroup.SetLayout(urlLayout)

	hint := mustLabel(urlGroup, "每行一个 URL，支持批量粘贴；也可通过 -url / -urlFile 参数预填")
	hint.SetTextColor(walk.RGB(110, 110, 110))
	a.urlEdit = mustTextEdit(urlGroup)
	_ = a.urlEdit.SetMinMaxSize(walk.Size{Width: 0, Height: 62}, walk.Size{Width: 0, Height: 96})

	urlButtons := mustComposite(urlGroup)
	urlButtonsLayout := walk.NewHBoxLayout()
	urlButtonsLayout.SetSpacing(8)
	_ = urlButtons.SetLayout(urlButtonsLayout)
	a.addBtn = mustButton(urlButtons, "添加到队列")
	a.importBtn = mustButton(urlButtons, "从文件导入")
	a.clearQueueBtn = mustButton(urlButtons, "清空队列")
	_, _ = walk.NewHSpacer(urlButtons)

	// 下载队列
	queueGroup := mustGroupBox(page, "下载队列")
	queueGroupLayout := walk.NewVBoxLayout()
	queueGroupLayout.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	queueGroupLayout.SetSpacing(6)
	_ = queueGroup.SetLayout(queueGroupLayout)

	a.queueTable = mustTableView(queueGroup)
	addTableColumn(a.queueTable, "标题", 240)
	addTableColumn(a.queueTable, "URL", 380)
	addTableColumn(a.queueTable, "状态", 80)
	addTableColumn(a.queueTable, "进度", 60)
	addTableColumn(a.queueTable, "错误", 220)
	_ = a.queueTable.SetColumnsSizable(true)
	_ = a.queueTable.SetLastColumnStretched(true)
	_ = a.queueTable.SetMultiSelection(false)
	a.queueTable.SetAlternatingRowBG(true)
	a.queueModel = &guiQueueModel{items: a.queue}
	if err := a.queueTable.SetModel(a.queueModel); err != nil {
		return err
	}
	queueGroupLayout.SetStretchFactor(a.queueTable, 1)

	queueButtons := mustComposite(queueGroup)
	queueButtonLayout := walk.NewHBoxLayout()
	queueButtonLayout.SetSpacing(8)
	_ = queueButtons.SetLayout(queueButtonLayout)
	a.startBtn = mustButton(queueButtons, "开始下载")
	a.stopBtn = mustButton(queueButtons, "停止")
	a.retryBtn = mustButton(queueButtons, "重试失败")
	a.removeBtn = mustButton(queueButtons, "移除选中")
	a.openDirBtn = mustButton(queueButtons, "打开保存目录")
	_, _ = walk.NewHSpacer(queueButtons)
	a.stopBtn.SetEnabled(false)

	// 运行状态
	statusGroup := mustGroupBox(page, "运行状态")
	statusLayout := walk.NewVBoxLayout()
	statusLayout.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	statusLayout.SetSpacing(6)
	_ = statusGroup.SetLayout(statusLayout)

	progressComp := mustComposite(statusGroup)
	progressLayout := walk.NewHBoxLayout()
	progressLayout.SetSpacing(8)
	_ = progressComp.SetLayout(progressLayout)
	a.currentLabel = mustLabel(progressComp, "当前: -")
	a.currentLabel.SetTextColor(walk.RGB(70, 70, 70))
	_ = a.currentLabel.SetMinMaxSize(walk.Size{Width: 300, Height: 0}, walk.Size{Width: 300, Height: 0})
	a.progressBar = mustProgressBar(progressComp)
	a.progressBar.SetRange(0, 100)
	progressLayout.SetStretchFactor(a.currentLabel, 0)
	progressLayout.SetStretchFactor(a.progressBar, 1)

	a.logEdit = mustTextEdit(statusGroup)
	_ = a.logEdit.SetReadOnly(true)
	_ = a.logEdit.SetMinMaxSize(walk.Size{Width: 0, Height: 140}, walk.Size{Width: 0, Height: 300})
	statusLayout.SetStretchFactor(a.logEdit, 1)

	vbox.SetStretchFactor(queueGroup, 2)
	vbox.SetStretchFactor(statusGroup, 1)
	return nil
}

func (a *guiApp) buildSettingsPage(page *walk.TabPage) error {
	vbox := walk.NewVBoxLayout()
	vbox.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	vbox.SetSpacing(10)
	_ = page.SetLayout(vbox)

	hint := mustLabel(page, "命令行参数（-saveDir / -thread / -httpTimeout / -chromeTimeout / -chromePath / -cookies）会覆盖配置文件中的对应项。")
	hint.SetTextColor(walk.RGB(110, 110, 110))

	downloadGroup := mustGroupBox(page, "下载设置")
	downloadGrid := walk.NewGridLayout()
	downloadGrid.SetMargins(walk.Margins{HNear: 12, VNear: 12, HFar: 12, VFar: 12})
	downloadGrid.SetSpacing(10)
	downloadGrid.SetColumnStretchFactor(1, 1)
	_ = downloadGroup.SetLayout(downloadGrid)

	row := 0
	a.saveDirEdit = mustLineEdit(downloadGroup, a.config.SaveDirectory)
	browseSaveDir := mustButton(downloadGroup, "浏览...")
	addGridRow(downloadGrid, downloadGroup, row, "保存目录", a.saveDirEdit, browseSaveDir)
	row++
	a.threadEdit = mustNumberEdit(downloadGroup, float64(a.config.ThreadCount), 1, 100)
	addGridRow(downloadGrid, downloadGroup, row, "下载线程数", a.threadEdit, nil)
	row++
	a.httpTimeoutEdit = mustNumberEdit(downloadGroup, float64(a.config.HTTPTimeout), 1, 3600)
	addGridRow(downloadGrid, downloadGroup, row, "HTTP 超时（秒）", a.httpTimeoutEdit, nil)

	loginGroup := mustGroupBox(page, "登录设置")
	loginGrid := walk.NewGridLayout()
	loginGrid.SetMargins(walk.Margins{HNear: 12, VNear: 12, HFar: 12, VFar: 12})
	loginGrid.SetSpacing(10)
	loginGrid.SetColumnStretchFactor(1, 1)
	_ = loginGroup.SetLayout(loginGrid)

	row = 0
	a.chromeTimeoutEdit = mustNumberEdit(loginGroup, float64(a.config.ChromeTimeout), 1, 1440)
	addGridRow(loginGrid, loginGroup, row, "登录超时（分钟）", a.chromeTimeoutEdit, nil)
	row++
	a.chromePathEdit = mustLineEdit(loginGroup, a.config.ChromePath)
	browseChrome := mustButton(loginGroup, "浏览...")
	addGridRow(loginGrid, loginGroup, row, "Chrome 路径", a.chromePathEdit, browseChrome)
	row++
	a.cookiesEdit = mustLineEdit(loginGroup, a.config.CookiesFile)
	browseCookies := mustButton(loginGroup, "浏览...")
	addGridRow(loginGrid, loginGroup, row, "Cookies 文件", a.cookiesEdit, browseCookies)

	_, _ = walk.NewVSpacer(page)

	buttons := mustComposite(page)
	btnLayout := walk.NewHBoxLayout()
	btnLayout.SetSpacing(8)
	_ = buttons.SetLayout(btnLayout)
	_, _ = walk.NewHSpacer(buttons)
	a.saveConfigBtn = mustButton(buttons, "保存配置")

	a.saveDirEdit.SetToolTipText("下载视频保存目录")
	a.threadEdit.SetToolTipText("m3u8 分片下载线程数，1-100")
	a.httpTimeoutEdit.SetToolTipText("所有 HTTP 请求（含分片下载）的总超时")
	a.chromeTimeoutEdit.SetToolTipText("等待 Chrome 登录的超时时间")
	a.chromePathEdit.SetToolTipText("留空则自动查找 Chrome/Chromium")
	a.cookiesEdit.SetToolTipText("登录后保存 Cookies 的文件路径")

	a.saveDirEdit.SetCueBanner("例如 video/ 或 D:\\Downloads\\video")
	a.chromePathEdit.SetCueBanner("留空自动查找")
	a.cookiesEdit.SetCueBanner("Cookies JSON 路径")
	return nil
}

func (a *guiApp) buildHistoryPage(page *walk.TabPage) error {
	vbox := walk.NewVBoxLayout()
	vbox.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	vbox.SetSpacing(8)
	_ = page.SetLayout(vbox)

	historyGroup := mustGroupBox(page, "下载历史")
	groupLayout := walk.NewVBoxLayout()
	groupLayout.SetMargins(walk.Margins{HNear: 10, VNear: 10, HFar: 10, VFar: 10})
	groupLayout.SetSpacing(6)
	_ = historyGroup.SetLayout(groupLayout)

	a.historyTable = mustTableView(historyGroup)
	addTableColumn(a.historyTable, "时间", 150)
	addTableColumn(a.historyTable, "标题", 240)
	addTableColumn(a.historyTable, "状态", 80)
	addTableColumn(a.historyTable, "URL", 360)
	addTableColumn(a.historyTable, "保存路径", 260)
	_ = a.historyTable.SetColumnsSizable(true)
	_ = a.historyTable.SetLastColumnStretched(true)
	a.historyTable.SetAlternatingRowBG(true)
	a.historyModel = &guiHistoryModel{items: a.history}
	if err := a.historyTable.SetModel(a.historyModel); err != nil {
		return err
	}
	groupLayout.SetStretchFactor(a.historyTable, 1)

	buttons := mustComposite(historyGroup)
	btnLayout := walk.NewHBoxLayout()
	btnLayout.SetSpacing(8)
	_ = buttons.SetLayout(btnLayout)
	a.clearHistoryBtn = mustButton(buttons, "清空历史")
	openSaveDir := mustButton(buttons, "打开保存目录")
	_, _ = walk.NewHSpacer(buttons)

	a.clearHistoryBtn.Clicked().Attach(a.onClearHistory)
	openSaveDir.Clicked().Attach(func() { a.openSaveDirectory() })

	vbox.SetStretchFactor(historyGroup, 1)
	return nil
}

func (a *guiApp) bindEvents() {
	a.loginBtn.Clicked().Attach(a.onLogin)
	a.refreshBtn.Clicked().Attach(a.onRefresh)
	a.addBtn.Clicked().Attach(a.onAddURLs)
	a.importBtn.Clicked().Attach(a.onImportURLs)
	a.clearQueueBtn.Clicked().Attach(a.onClearQueue)
	a.startBtn.Clicked().Attach(a.onStart)
	a.stopBtn.Clicked().Attach(a.onStop)
	a.retryBtn.Clicked().Attach(a.onRetryFailed)
	a.removeBtn.Clicked().Attach(a.onRemoveSelected)
	a.openDirBtn.Clicked().Attach(func() { a.openSaveDirectory() })
	a.saveConfigBtn.Clicked().Attach(a.onSaveConfig)

	a.mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if !a.isBusy() {
			return
		}
		answer := walk.MsgBox(a.mw, "退出", "任务正在进行，确定退出并终止当前下载？",
			walk.MsgBoxYesNo|walk.MsgBoxIconQuestion|walk.MsgBoxDefButton2)
		if answer != walk.DlgCmdYes {
			*canceled = true
			return
		}
		a.stopCurrent()
	})
}

func (a *guiApp) onLogin() {
	if a.isBusy() {
		return
	}
	if err := a.applySettingsFromUI(false); err != nil {
		walk.MsgBox(a.mw, "配置错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	go a.runLogin()
}

func (a *guiApp) runLogin() {
	a.ui(func() {
		a.setLoginUI(true)
		a.cookieStatus.SetText("Cookies: 登录中...")
		a.footer.SetText("等待钉钉登录...")
	})

	args := []string{
		"-login",
		"-config=" + a.configPath,
		"-cookies=" + a.config.CookiesFile,
		"-chromeTimeout=" + strconv.Itoa(a.config.ChromeTimeout),
	}
	if a.config.ChromePath != "" {
		args = append(args, "-chromePath="+a.config.ChromePath)
	}

	code, err := a.runCLI(args, func(line string) {
		a.appendLog("[登录] " + line)
	})

	a.ui(func() {
		a.setLoginUI(false)
		a.refreshCookieStatus()
		a.footer.SetText("就绪")
	})
	if err != nil || code != 0 {
		a.appendLog(fmt.Sprintf("[登录] 失败: %v (exit=%d)", err, code))
	} else {
		a.appendLog("[登录] 完成")
	}
}

func (a *guiApp) onRefresh() {
	if !a.isRunning() {
		if err := a.applySettingsFromUI(false); err != nil {
			walk.MsgBox(a.mw, "配置错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
	}
	a.refreshCookieStatus()
	a.appendLog("已刷新 Cookies 状态")
}

func (a *guiApp) refreshCookieStatus() {
	ok := cookies.Valid(a.config.CookiesFile)
	if ok {
		a.cookieStatus.SetText("Cookies: 有效")
		a.cookieStatus.SetTextColor(walk.RGB(0, 135, 75))
	} else {
		a.cookieStatus.SetText("Cookies: 无效 / 未登录")
		a.cookieStatus.SetTextColor(walk.RGB(200, 55, 55))
	}
}

func (a *guiApp) onAddURLs() {
	urls := splitURLLines(a.urlEdit.Text())
	if len(urls) == 0 {
		walk.MsgBox(a.mw, "提示", "没有可添加的 URL", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	a.addQueueURLs(urls)
	_ = a.urlEdit.SetText("")
}

func (a *guiApp) onImportURLs() {
	dlg := &walk.FileDialog{
		Title:          "选择包含回放 URL 的文件",
		InitialDirPath: filepath.Dir(a.configPath),
		Filter:         "文本文件 (*.txt)|*.txt|所有文件 (*.*)|*.*",
	}
	ok, err := dlg.ShowOpen(a.mw)
	if err != nil {
		a.appendLog("打开文件失败: " + err.Error())
		return
	}
	if !ok {
		return
	}
	data, err := os.ReadFile(dlg.FilePath)
	if err != nil {
		walk.MsgBox(a.mw, "读取失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	urls := splitURLLines(string(data))
	if len(urls) == 0 {
		walk.MsgBox(a.mw, "提示", "文件中没有可用的 URL", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	a.addQueueURLs(urls)
}

func (a *guiApp) addQueueURLs(urls []string) {
	a.mu.Lock()
	existing := make(map[string]bool, len(a.queue))
	for _, it := range a.queue {
		existing[it.URL] = true
	}
	added := 0
	for _, u := range urls {
		u = strings.TrimSpace(u)
		if u == "" || strings.HasPrefix(u, "#") || existing[u] {
			continue
		}
		existing[u] = true
		a.queue = append(a.queue, &guiQueueItem{URL: u, Status: guiStatusWaiting})
		added++
	}
	a.mu.Unlock()

	a.queueModel.items = a.queue
	a.queueModel.PublishRowsReset()
	if len(a.queue) > 0 {
		_ = a.queueTable.SetCurrentIndex(len(a.queue) - 1)
	}
	a.appendLogUI(fmt.Sprintf("已添加 %d 个 URL（当前队列 %d 个）", added, len(a.queue)))
}

func (a *guiApp) onClearQueue() {
	if a.isRunning() {
		walk.MsgBox(a.mw, "提示", "下载进行中，不能清空队列", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	a.mu.Lock()
	a.queue = []*guiQueueItem{}
	a.mu.Unlock()
	a.queueModel.items = a.queue
	a.queueModel.PublishRowsReset()
	a.appendLog("队列已清空")
}

func (a *guiApp) onRemoveSelected() {
	if a.isRunning() {
		walk.MsgBox(a.mw, "提示", "下载进行中，不能移除任务", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	idx := a.queueTable.CurrentIndex()
	if idx < 0 || idx >= len(a.queue) {
		return
	}
	a.mu.Lock()
	a.queue = append(a.queue[:idx], a.queue[idx+1:]...)
	a.mu.Unlock()
	a.queueModel.items = a.queue
	a.queueModel.PublishRowsReset()
}

func (a *guiApp) onRetryFailed() {
	if a.isRunning() {
		return
	}
	a.mu.Lock()
	changed := 0
	for _, it := range a.queue {
		if it.Status == guiStatusFailed || it.Status == guiStatusStopped {
			it.Status = guiStatusWaiting
			it.Progress = 0
			it.Err = ""
			it.lastLogProgress = 0
			it.historyRecorded = false
			changed++
		}
	}
	a.mu.Unlock()
	if changed > 0 {
		a.queueModel.PublishRowsReset()
		a.appendLog(fmt.Sprintf("已重置 %d 个失败/停止任务", changed))
	}
}

func (a *guiApp) onStart() {
	if a.isRunning() {
		return
	}
	if err := a.applySettingsFromUI(false); err != nil {
		walk.MsgBox(a.mw, "配置错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	if !cookies.Valid(a.config.CookiesFile) {
		answer := walk.MsgBox(a.mw, "需要登录", "Cookies 无效或不存在，是否现在登录钉钉？",
			walk.MsgBoxYesNo|walk.MsgBoxIconQuestion)
		if answer == walk.DlgCmdYes {
			go a.runLogin()
		}
		return
	}

	a.mu.Lock()
	pending := 0
	for _, it := range a.queue {
		if it.Status != guiStatusDone {
			pending++
			it.Status = guiStatusWaiting
			it.Progress = 0
			it.Err = ""
			it.lastLogProgress = 0
			it.historyRecorded = false
		}
	}
	if pending == 0 {
		a.mu.Unlock()
		walk.MsgBox(a.mw, "提示", "队列中没有待下载任务", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	a.running = true
	a.stopRequested = false
	a.mu.Unlock()

	a.queueModel.PublishRowsReset()
	a.setRunningUI(true)
	a.setCurrentText("当前: -")
	a.progressBar.SetValue(0)
	a.footer.SetText("开始下载...")
	a.appendLog(fmt.Sprintf("开始下载，共 %d 个任务", pending))
	go a.runQueue()
}

func (a *guiApp) onStop() {
	if !a.isRunning() {
		return
	}
	a.stopBtn.SetEnabled(false)
	a.footer.SetText("正在停止...")
	a.appendLog("正在停止当前任务...")
	a.stopCurrent()
}

func (a *guiApp) stopCurrent() {
	a.mu.Lock()
	a.stopRequested = true
	pid := a.currentPID
	a.mu.Unlock()
	if pid != 0 {
		killProcessTree(pid)
	}
}

func (a *guiApp) runQueue() {
	defer func() {
		a.mu.Lock()
		a.running = false
		a.stopRequested = false
		a.mu.Unlock()
		a.ui(func() {
			a.setRunningUI(false)
			a.stopBtn.SetEnabled(false)
			a.setCurrentText("当前: -")
			a.progressBar.SetValue(0)
			a.footer.SetText("队列结束")
		})
	}()

	a.mu.Lock()
	total := len(a.queue)
	a.mu.Unlock()

	for idx := 0; idx < total; idx++ {
		a.mu.Lock()
		stop := a.stopRequested
		it := a.queue[idx]
		a.mu.Unlock()
		if stop {
			break
		}
		if it.Status == guiStatusDone {
			continue
		}

		it.Status = guiStatusRunning
		it.Progress = 0
		it.Err = ""
		it.lastLogProgress = 0
		it.lastUIProgress = 0
		it.lastUITime = time.Time{}
		it.StartedAt = time.Now()
		it.FinishedAt = time.Time{}
		a.updateQueueRow(idx)
		a.ui(func() {
			a.setCurrentText("当前: " + it.displayName())
			a.progressBar.SetValue(0)
			a.footer.SetText("正在下载...")
		})
		a.appendLog("开始下载: " + it.URL)

		code, err := a.runCLI(a.buildDownloadArgs(it), func(line string) {
			a.handleCLILine(idx, line)
		})

		a.mu.Lock()
		stop = a.stopRequested
		a.mu.Unlock()

		if it.Status != guiStatusDone {
			if stop {
				it.Status = guiStatusStopped
			} else {
				it.Status = guiStatusFailed
				if it.Err == "" {
					if err != nil {
						it.Err = err.Error()
					} else {
						it.Err = fmt.Sprintf("退出码 %d", code)
					}
				}
			}
		}
		it.FinishedAt = time.Now()
		a.updateQueueRow(idx)
		a.appendLog(fmt.Sprintf("结束: %s (%s)", it.displayName(), it.Status))
		a.addHistory(it)
		if stop {
			break
		}
	}
}

func (a *guiApp) buildDownloadArgs(it *guiQueueItem) []string {
	args := []string{
		"-config=" + a.configPath,
		"-url=" + it.URL,
		"-saveDir=" + a.config.SaveDirectory,
		"-thread=" + strconv.Itoa(a.config.ThreadCount),
		"-httpTimeout=" + strconv.Itoa(a.config.HTTPTimeout),
		"-chromeTimeout=" + strconv.Itoa(a.config.ChromeTimeout),
		"-cookies=" + a.config.CookiesFile,
	}
	if a.config.ChromePath != "" {
		args = append(args, "-chromePath="+a.config.ChromePath)
	}
	return args
}

func (a *guiApp) handleCLILine(idx int, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if idx < 0 || idx >= len(a.queue) {
		a.appendLog(line)
		return
	}
	it := a.queue[idx]

	if strings.Contains(line, "Progress:") {
		if m := guiProgressRe.FindStringSubmatch(line); len(m) == 2 {
			if p, err := strconv.ParseFloat(m[1], 64); err == nil {
				it.Progress = int(p)
				now := time.Now()
				due := it.Progress >= 100 ||
					(it.Progress != it.lastUIProgress && now.Sub(it.lastUITime) >= 200*time.Millisecond)
				if due {
					it.lastUIProgress = it.Progress
					it.lastUITime = now
					a.updateQueueRow(idx)
					progress := it.Progress
					a.ui(func() {
						a.progressBar.SetValue(progress)
					})
				}
				if it.Progress >= it.lastLogProgress+5 || it.Progress >= 100 {
					it.lastLogProgress = it.Progress
					a.appendLog(fmt.Sprintf("[%s] 进度 %d%%", it.displayName(), it.Progress))
				}
			}
		}
		return
	}

	a.appendLog(line)
	changed := false
	switch {
	case strings.Contains(line, "标题:"):
		it.Title = strings.TrimSpace(strings.TrimPrefix(line, "标题:"))
		changed = true
	case strings.Contains(line, "保存文件名:"):
		it.Name = strings.TrimSpace(strings.TrimPrefix(line, "保存文件名:"))
		changed = true
	case strings.Contains(line, "正在转换ts为mp4"):
		it.Status = guiStatusConverting
		changed = true
	case strings.Contains(line, "转换完成"):
		it.Status = guiStatusDone
		it.Progress = 100
		changed = true
	case strings.Contains(line, "下载成功"):
		if it.Status != guiStatusDone {
			it.Status = guiStatusConverting
		}
		changed = true
	case strings.Contains(line, "错误:") ||
		strings.Contains(line, "处理失败") ||
		strings.Contains(line, "下载失败") ||
		strings.Contains(line, "转换失败"):
		it.Status = guiStatusFailed
		it.Err = line
		changed = true
	}

	if changed {
		a.updateQueueRow(idx)
		a.ui(func() {
			a.setCurrentText("当前: " + it.displayName())
		})
	}
}

// setCurrentText 仅在文本变化时更新，避免高频进度刷新导致组件闪烁。
func (a *guiApp) setCurrentText(text string) {
	if a.currentText == text {
		return
	}
	a.currentText = text
	a.currentLabel.SetText(text)
}

func (a *guiApp) updateQueueRow(idx int) {
	a.ui(func() {
		if idx >= 0 && idx < len(a.queueModel.items) {
			a.queueModel.PublishRowChanged(idx)
		}
	})
}

func (a *guiApp) runCLI(args []string, onLine func(string)) (int, error) {
	cmd := exec.Command(a.exePath, args...)
	cmd.Env = append(os.Environ(), "GODINGTALK_NO_CONSOLE=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: guiCreateNoWindow,
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return -1, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return -1, err
	}
	if err := cmd.Start(); err != nil {
		return -1, err
	}

	a.mu.Lock()
	a.currentCmd = cmd
	a.currentPID = cmd.Process.Pid
	a.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		readProcessPipe(stdout, onLine)
	}()
	go func() {
		defer wg.Done()
		readProcessPipe(stderr, onLine)
	}()
	wg.Wait()

	err = cmd.Wait()

	a.mu.Lock()
	a.currentCmd = nil
	a.currentPID = 0
	a.mu.Unlock()

	if err == nil {
		return 0, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode(), err
	}
	return -1, err
}

func (a *guiApp) applySettingsFromUI(save bool) error {
	saveDir := strings.TrimSpace(a.saveDirEdit.Text())
	if saveDir == "" {
		return fmt.Errorf("保存目录不能为空")
	}
	thread := int(a.threadEdit.Value())
	if thread < 1 || thread > 100 {
		return fmt.Errorf("下载线程数必须在 1-100 之间")
	}
	httpTimeout := int(a.httpTimeoutEdit.Value())
	if httpTimeout < 1 {
		return fmt.Errorf("HTTP 超时必须大于 0")
	}
	chromeTimeout := int(a.chromeTimeoutEdit.Value())
	if chromeTimeout < 1 {
		return fmt.Errorf("登录超时必须大于 0")
	}
	cookiesFile := strings.TrimSpace(a.cookiesEdit.Text())
	if cookiesFile == "" {
		cookiesFile = a.config.CookiesFile
	}

	a.config.SaveDirectory = platform.NormalizeForRuntime(saveDir)
	a.config.ThreadCount = thread
	a.config.HTTPTimeout = httpTimeout
	a.config.ChromeTimeout = chromeTimeout
	a.config.ChromePath = platform.NormalizeForRuntime(strings.TrimSpace(a.chromePathEdit.Text()))
	a.config.CookiesFile = platform.NormalizeForRuntime(cookiesFile)

	if save {
		if err := config.Save(a.configPath, a.config); err != nil {
			return fmt.Errorf("保存配置失败: %w", err)
		}
	}
	return nil
}

func (a *guiApp) onSaveConfig() {
	if a.isRunning() {
		walk.MsgBox(a.mw, "提示", "下载进行中，不能修改配置", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	if err := a.applySettingsFromUI(true); err != nil {
		walk.MsgBox(a.mw, "保存失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	a.appendLog("配置已保存: " + a.configPath)
	a.refreshCookieStatus()
	walk.MsgBox(a.mw, "提示", "配置已保存", walk.MsgBoxOK|walk.MsgBoxIconInformation)
}

func (a *guiApp) openSaveDirectory() {
	dir := a.config.SaveDirectory
	if v := strings.TrimSpace(a.saveDirEdit.Text()); v != "" {
		dir = v
	}
	dir = platform.NormalizeForRuntime(dir)
	if dir == "" {
		dir = "."
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		walk.MsgBox(a.mw, "打开失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	cmd := exec.Command("explorer.exe", dir)
	if err := cmd.Start(); err != nil {
		walk.MsgBox(a.mw, "打开失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func (a *guiApp) onClearHistory() {
	if walk.MsgBox(a.mw, "清空历史", "确定清空全部下载历史？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
		return
	}
	a.mu.Lock()
	a.history = []guiHistoryItem{}
	a.mu.Unlock()
	a.saveHistory()
	a.historyModel.items = a.history
	a.historyModel.PublishRowsReset()
}

func (a *guiApp) loadHistory() {
	data, err := os.ReadFile(a.historyPath)
	if err != nil {
		return
	}
	var items []guiHistoryItem
	if err := json.Unmarshal(data, &items); err != nil {
		return
	}
	a.history = items
}

func (a *guiApp) saveHistory() {
	a.mu.Lock()
	data, err := json.MarshalIndent(a.history, "", "  ")
	a.mu.Unlock()
	if err != nil {
		return
	}
	_ = os.WriteFile(a.historyPath, data, 0644)
}

func (a *guiApp) addHistory(it *guiQueueItem) {
	if it.historyRecorded {
		return
	}
	if it.Status != guiStatusDone && it.Status != guiStatusFailed {
		return
	}
	it.historyRecorded = true

	savePath := a.config.SaveDirectory
	if it.Name != "" {
		savePath = filepath.Join(a.config.SaveDirectory, it.Name+".mp4")
	}
	item := guiHistoryItem{
		Time:     time.Now().Format("2006-01-02 15:04:05"),
		Title:    it.displayName(),
		Status:   it.Status,
		URL:      it.URL,
		SavePath: savePath,
		Err:      it.Err,
	}

	a.mu.Lock()
	a.history = append([]guiHistoryItem{item}, a.history...)
	if len(a.history) > 500 {
		a.history = a.history[:500]
	}
	history := append([]guiHistoryItem(nil), a.history...)
	a.mu.Unlock()

	a.saveHistory()
	a.ui(func() {
		a.historyModel.items = history
		a.historyModel.PublishRowsReset()
	})
}

func (a *guiApp) setRunningUI(running bool) {
	a.startBtn.SetEnabled(!running)
	a.stopBtn.SetEnabled(running)
	a.retryBtn.SetEnabled(!running)
	a.addBtn.SetEnabled(!running)
	a.importBtn.SetEnabled(!running)
	a.clearQueueBtn.SetEnabled(!running)
	a.removeBtn.SetEnabled(!running)
	a.loginBtn.SetEnabled(!running)
	a.saveConfigBtn.SetEnabled(!running)
}

func (a *guiApp) setLoginUI(busy bool) {
	a.loginBtn.SetEnabled(!busy)
	a.refreshBtn.SetEnabled(!busy)
	if busy {
		a.startBtn.SetEnabled(false)
	} else {
		a.startBtn.SetEnabled(!a.isRunning())
	}
}

func (a *guiApp) isRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running
}

func (a *guiApp) isBusy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.running || a.currentPID != 0
}

func (a *guiApp) ui(f func()) {
	if a.mw == nil || a.mw.IsDisposed() {
		return
	}
	a.mw.Synchronize(f)
}

func (a *guiApp) appendLog(line string) {
	if strings.TrimSpace(line) == "" {
		return
	}
	a.ui(func() {
		a.appendLogUI(line)
	})
}

func (a *guiApp) appendLogUI(line string) {
	if a.logEdit == nil {
		return
	}
	a.pendingLog.WriteString(time.Now().Format("15:04:05"))
	a.pendingLog.WriteString("  ")
	a.pendingLog.WriteString(line)
	a.pendingLog.WriteString("\r\n")

	// 批量刷新日志，避免每条输出都整块重绘导致组件闪烁。
	if a.logFlushScheduled {
		return
	}
	a.logFlushScheduled = true
	time.AfterFunc(200*time.Millisecond, func() {
		a.ui(a.flushLogUI)
	})
}

func (a *guiApp) flushLogUI() {
	a.logFlushScheduled = false
	if a.logEdit == nil || a.pendingLog.Len() == 0 {
		return
	}
	pending := a.pendingLog.String()
	a.pendingLog.Reset()
	a.logBuf.WriteString(pending)

	trimmed := false
	if a.logBuf.Len() > 200000 {
		s := a.logBuf.String()
		cut := len(s) - 150000
		if idx := strings.IndexByte(s[cut:], '\n'); idx >= 0 {
			cut += idx + 1
		}
		s = s[cut:]
		a.logBuf.Reset()
		a.logBuf.WriteString(s)
		trimmed = true
	}

	if trimmed {
		text := a.logBuf.String()
		_ = a.logEdit.SetText(text)
		a.logEdit.SetTextSelection(len(text), len(text))
	} else {
		a.logEdit.AppendText(pending)
		a.logEdit.SetTextSelection(a.logEdit.TextLength(), a.logEdit.TextLength())
	}
	a.logEdit.ScrollToCaret()
}

// readProcessPipe 按 \r 或 \n 切分日志，兼容进度条的原地刷新。
func readProcessPipe(r io.Reader, onLine func(string)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	scanner.Split(func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		for i, b := range data {
			if b == '\n' || b == '\r' {
				return i + 1, data[:i], nil
			}
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for scanner.Scan() {
		line := guiANSIRe.ReplaceAllString(scanner.Text(), "")
		line = strings.TrimSpace(line)
		if line != "" {
			onLine(line)
		}
	}
}

func killProcessTree(pid int) {
	cmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: guiCreateNoWindow}
	_ = cmd.Run()
}

func splitURLLines(text string) []string {
	var urls []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		urls = append(urls, line)
	}
	return urls
}

func resolveConfigPath(path string) string {
	if path == "" || path == "config.json" {
		if dir, err := config.Dir(); err == nil {
			return filepath.Join(dir, "config.json")
		}
		return "config.json"
	}
	return path
}

func hideConsole() {
	if hwnd := win.GetConsoleWindow(); hwnd != 0 {
		win.ShowWindow(hwnd, win.SW_HIDE)
	}
}

func addTableColumn(tv *walk.TableView, title string, width int) {
	col := walk.NewTableViewColumn()
	_ = col.SetTitle(title)
	_ = col.SetWidth(width)
	_ = tv.Columns().Add(col)
}

func addGridRow(grid *walk.GridLayout, parent walk.Container, row int, labelText string, edit walk.Widget, extra walk.Widget) {
	label := mustLabel(parent, labelText)
	_ = grid.SetRange(label, walk.Rectangle{X: 0, Y: row, Width: 1, Height: 1})
	_ = grid.SetRange(edit, walk.Rectangle{X: 1, Y: row, Width: 1, Height: 1})
	if extra != nil {
		_ = grid.SetRange(extra, walk.Rectangle{X: 2, Y: row, Width: 1, Height: 1})
	}
}

func loadAppIcon() *walk.Icon {
	img, err := png.Decode(bytes.NewReader(assets.IconPNG))
	if err != nil {
		return nil
	}
	icon, err := walk.NewIconFromImage(img)
	if err != nil {
		return nil
	}
	return icon
}

func mustComposite(parent walk.Container) *walk.Composite {
	w, err := walk.NewComposite(parent)
	if err != nil {
		panic(err)
	}
	return w
}

func mustGroupBox(parent walk.Container, title string) *walk.GroupBox {
	w, err := walk.NewGroupBox(parent)
	if err != nil {
		panic(err)
	}
	if err := w.SetTitle(title); err != nil {
		panic(err)
	}
	return w
}

func mustTabWidget(parent walk.Container) *walk.TabWidget {
	w, err := walk.NewTabWidget(parent)
	if err != nil {
		panic(err)
	}
	return w
}

func mustTabPage(title string) *walk.TabPage {
	w, err := walk.NewTabPage()
	if err != nil {
		panic(err)
	}
	if err := w.SetTitle(title); err != nil {
		panic(err)
	}
	return w
}

func mustLabel(parent walk.Container, text string) *walk.Label {
	w, err := walk.NewLabel(parent)
	if err != nil {
		panic(err)
	}
	_ = w.SetText(text)
	return w
}

func mustButton(parent walk.Container, text string) *walk.PushButton {
	w, err := walk.NewPushButton(parent)
	if err != nil {
		panic(err)
	}
	_ = w.SetText(text)
	return w
}

func mustLineEdit(parent walk.Container, text string) *walk.LineEdit {
	w, err := walk.NewLineEdit(parent)
	if err != nil {
		panic(err)
	}
	_ = w.SetText(text)
	return w
}

func mustNumberEdit(parent walk.Container, value, min, max float64) *walk.NumberEdit {
	w, err := walk.NewNumberEdit(parent)
	if err != nil {
		panic(err)
	}
	_ = w.SetRange(min, max)
	_ = w.SetDecimals(0)
	_ = w.SetValue(value)
	return w
}

func mustTextEdit(parent walk.Container) *walk.TextEdit {
	w, err := walk.NewTextEdit(parent)
	if err != nil {
		panic(err)
	}
	return w
}

func mustProgressBar(parent walk.Container) *walk.ProgressBar {
	w, err := walk.NewProgressBar(parent)
	if err != nil {
		panic(err)
	}
	return w
}

func mustTableView(parent walk.Container) *walk.TableView {
	w, err := walk.NewTableView(parent)
	if err != nil {
		panic(err)
	}
	return w
}
