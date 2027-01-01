# WeBan-Gui 安全微伴桌面版

安全微伴自动学习与考试工具的图形界面增强版。

## 这个项目是什么

本项目是 [hangone/WeBan](https://github.com/hangone/WeBan) 的衍生项目（fork），在保留原项目学习、考试、题库、验证码、多账号并发、TUI 与纯文本模式的基础上，重点增加了桌面图形界面和可视化配置能力：

- **图形界面（Wails v3）**：账号列表、实时日志、开始/停止、运行进度、深浅色主题。
- **设置界面**：账号、学习、考试、视频、网络、AI、调试、高级 TOML 分组表单。
- **首次运行向导**：程序目录没有 `config.toml` 时自动弹出，引导填写学校、账号和偏好。
- **学校校验**：填写学校全称后可点「验证」，通过学校列表接口确认学校代码是否存在。
- **TUI 设置页**：终端界面按 `s` 打开键盘可操作的设置页，可直接修改常用配置并保存。
- **调试模式**：默认不显示控制台、不保存日志；开启后才显示终端并把调试日志写入本地。
- **Windows / Linux 多架构构建**：Windows 提供 amd64 / arm64 单文件（同时含 GUI 与 TUI），Linux 提供 amd64 / arm64。

## 与原项目的关系

- 本仓库是**非官方 fork**，核心的登录、学习、考试、题库与验证码逻辑来自上游 [hangone/WeBan](https://github.com/hangone/WeBan)。
- 图形界面、设置界面、首次向导、学校校验、TUI 设置页与多架构构建脚本由本项目改造。
- 上游项目的完整原始文档已原样保留在 [README.upstream.md](README.upstream.md)，包括全部参数、辅助服务与常见问题说明；其中 Docker/服务器部署内容在本仓库已移除。
- 上游更新可以按需合并；如果问题只出现在图形界面或设置功能，请反馈到本项目仓库。

- 本项目仓库：<https://github.com/404-Wont-Fix/WeBan-Gui>
- 上游项目：<https://github.com/hangone/WeBan>

## 界面效果

图形界面设置页（主题与主界面一致，支持深浅色）：

![图形界面设置](images/gui-settings.png)

TUI 设置页（按 `s` 打开，方向键选择、回车编辑、`ctrl+s` 保存）：

![TUI 设置](images/tui-settings.png)

## 功能

- 自动翻页、处理课程选择题，按设定时长完成学习。
- 根据题库答题，支持单选和多选；题库外题目可随机作答或手动输入。
- 自动识别登录和课程验证码。
- 考试前后同步题库，满分模式可继续考试。
- 完成课程后检查平台进度。
- 左侧可勾选单个或多个账号运行，多账号并发、后台运行、桌面端单文件分发。
- 内置题库、配置模板与验证码识别权重。
- `debug` 开启后可查看请求和响应日志。

## 下载与运行

从本项目的 Releases 下载对应系统程序。一个可执行文件同时包含图形界面与终端界面，按启动方式自动选择，也可以手动指定：

| 文件 | 适用 |
| --- | --- |
| `WeBan-windows-amd64.exe` | Windows 64 位（Intel/AMD），GUI + TUI |
| `WeBan-windows-arm64.exe` | Windows on ARM，GUI + TUI |
| `WeBan-linux-amd64` | Linux amd64，TUI |
| `WeBan-linux-arm64` | Linux arm64，TUI |

文件名按 `WeBan-<系统>-<架构>` 规范命名，不再额外添加 GUI/TUI 后缀，因为同一个 Windows 程序两种界面都支持。

双击即可打开图形界面。同一个程序按启动方式自动选择界面：

```bash
WeBan-windows-amd64.exe --gui    # 强制图形界面
WeBan-windows-amd64.exe --tui    # 强制终端界面
WeBan-windows-amd64.exe --cli    # 强制纯文本输出
```

也可以设置环境变量 `WB_GUI=1` / `WB_GUI=0`。

## 首次运行

- 图形界面启动时，如果程序目录里没有已释放的 `config.toml`，会自动打开配置向导。
- 向导中填写学校全称（可点「验证」确认学校代码）、用户名和密码，再选择学习/考试偏好即可完成。
- AI 搜题默认关闭；如果开启，向导会多出一步，要求填写 AI 接口地址、模型与 API Key（Key 可留空）。
- 完成后生成精简的 `config.toml`，之后可在设置界面随时修改。
- 直接关闭向导不会生成配置，下次启动会再次进入向导。
- Windows 配置保存在程序目录；macOS / Linux 保存在运行命令的目录。可用 `--config` 指定配置文件，或用 `--data-dir` 指定数据目录。
- TUI 首次运行会释放配置模板，并按提示输入账号；之后按 `s` 可进入设置页。

## 设置界面

图形界面右上角 ⚙ 打开设置：

- **账号**：多账号增删，学校全称支持「验证」；左侧列表勾选要运行的账号。
- **学习**：学习模式、每门课学习时长、随机作答、最大并发数。
- **考试**：考试模式、答题等待时长、最低交卷匹配率。
- **视频**：视频倍速。
- **网络**：浏览器路径、CDP、验证码服务、jupiter 补发轨迹。
- **AI**：默认关闭；开启后填写接口地址、API Key、模型、超时、重试次数。
- **调试**：开启后显示终端并保存日志。
- **高级**：直接编辑原始 TOML，保存时会尽量保留未知键与账号级覆盖项。

TUI 在主界面按 `s` 打开设置页：`↑↓` 选择，`enter` 编辑或切换，`←→` 切换选项，`ctrl+s` 保存，`esc` 返回。

## 调试模式

- **默认**：GUI 不弹出黑色控制台窗口，也不创建 `logs/` 目录、不写入任何日志文件；运行信息只显示在界面日志面板中。
- **开启设置 → 调试 → 开启调试模式并保存**后：下一次点击「开始」会重新分配控制台窗口，并把主日志和账号日志写入 `logs/` 目录，同时输出更详细的请求/响应日志。
- 调试开关保存在 `config.toml` 的 `debug` 项，保存设置后生效。

## 配置文件

配置优先级：命令行参数 > 环境变量 > 配置文件。完整的参数、环境变量、辅助服务与常见问题说明见 [README.upstream.md](README.upstream.md)。

精简后的配置模板示例：

```toml
[settings]
study_mode = "true"
exam_mode = "true"
random_answer = true
study_time = "20,10"
video_speed = 2
exam_question_time = "3,3"
exam_submit_match_rate = 90
max_workers = 5
debug = false

[ai]
enable = false
base_url = "https://opencode.ai/zen/v1"
api_key = ""
model = "nemotron-3-ultra-free"
timeout = 60
max_retries = 2

[[account]]
tenant_name = ""
username = ""
password = ""
```

## 构建

需要 Go 1.26 或更新版本。Windows 单文件（GUI + TUI）双架构构建：

```powershell
pwsh scripts/build-gui.ps1
```

产物位于 `dist/`：

- `WeBan-windows-amd64.exe`
- `WeBan-windows-arm64.exe`

脚本默认使用 UPX 5.x 压缩（`--best --lzma`），压缩后 Windows 版约 5–6 MB；GitHub Actions 会自动下载 UPX 5.3.1，Linux 产物同样压缩。如果遇到杀毒软件误报或需要调试符号，可用 `-NoPack` 生成未压缩版本：

```powershell
pwsh scripts/build-gui.ps1 -NoPack
```

其他常用命令：

```bash
go build ./...                 # 纯 Go / CLI
go test ./internal/...         # 单元测试
go vet ./...                   # 静态检查
go build -tags gui .           # 本机图形界面
```

GitHub Actions：

- 推送到 `main` 会运行 CI（格式、vet、单测）。
- 推送 `v*` 标签或手动触发 `Build and Release` 会构建 Windows（amd64 / arm64 单文件，GUI + TUI）和 Linux（amd64 / arm64，TUI），并在标签构建时上传到 GitHub Releases。macOS 不在自动化构建范围内，也不提供 32 位产物。

发布示例：

```bash
git tag v4.0.8
git push origin v4.0.8
```

标签版本需与 `internal/version/version.go` 中的 `Current` 一致。使用带注释的标签（`git tag -a v4.0.8 -m "更新说明"`）时，注释内容会写入 Release 的「本版更新」；轻量标签则显示默认文案。

## 致谢

- [hangone/WeBan](https://github.com/hangone/WeBan)：本项目的基础项目，提供核心自动化逻辑与原始文档。
- [Coaixy/weiban-tool](https://github.com/Coaixy/weiban-tool)：提供题库和一些代码思路。
- [pooneyy/WeibanQuestionsBank](https://github.com/pooneyy/WeibanQuestionsBank)：提供题库。
- [Wails](https://wails.io/)、[Bubble Tea](https://github.com/charmbracelet/bubbletea)、[Lip Gloss](https://github.com/charmbracelet/lipgloss)、[chromedp](https://github.com/chromedp/chromedp) 等开源项目。
- 所有向上游提交题库、代码和问题反馈的贡献者。

## 其他

- 本项目仅供学习交流，请勿用于商业用途。
- 使用前请遵守所在学校与平台的使用规定，风险自负。
- 上游项目的完整说明与免责声明同样适用于本项目，见 [README.upstream.md](README.upstream.md)。
- 许可证见 [LICENSE](LICENSE)，并遵循上游项目的许可约定。
