# 概况与交付

Windows代理快捷设置（`proxy_switch`）v2.2.5 是原 PowerShell 项目的独立 Go + MyGo 原生 UI 重构版，原项目保持只读。应用面向 Windows 11，保存手动代理配置并切换当前用户系统代理，提供中文窗口、状态托盘、单实例唤醒和受保护退出。交付为 Windows x64 本地单 EXE 包，运行不依赖 PowerShell、Python、WebView2 或管理员权限。

项目使用 Go 1.27.4、MyGo v1.0.0-beta.12，许可证为 CC BY-NC-SA 4.0。版本由 `internal/buildinfo/VERSION` 与 `mygo.json` 共同记录，构建时同步核对应用清单。

# 规则与限制

- 项目记忆、架构、数据流和设计决策只在本文件维护，不另设独立架构、设计或项目记忆文件。
- 代理仅管理当前用户 `Internet Settings` 下的 `ProxyEnable`、`ProxyServer` 和 `ProxyOverride`。不管理 WinHTTP、PAC、自动检测设置，不检测代理服务可用性。
- 代理地址只接受 IPv4 或 IPv6，不接受域名、URL 或地址端口组合。例外条目去重不区分大小写，`<local>` 由本地地址开关统一生成。
- 实际配置保存在程序目录，公开示例为 `config.example.json`。保存要求目录可写，当前用户代理写入不需要管理员权限。
- 关闭代理只修改启用标志并保留其他设置；正常退出不是恢复启动前状态。强制结束进程或系统关机不能保证代理关闭。
- 默认不进行任何测试。只有用户明确要求测试时，才可在虚拟隔离环境中执行。禁止在日常使用的操作系统上运行测试，包括单元测试和使用内存后端的 UI 测试。
- 虚拟隔离环境中的 UI 自动化还须同时启用 `e2e` 构建与 `PROXY_SWITCH_UI_TEST=1`，使用内存后端，禁止写入真实注册表或系统代理。正式构建不包含自动化插件和测试后端。
- 构建统一使用 `pwsh -NoProfile -File .\build.ps1`，只生成本地版本，构建后停止。
- 不修改原项目，不为测试构造无关 EXE，不执行真实代理联调后将其表述为隔离测试结果。

# 设计与决策

## 配置与系统边界

`internal/core` 定义配置、状态和系统后端。配置读取检查必需字段与 JSON 类型，忽略旧配置中的额外字段。缺失文件使用默认配置，损坏文件由界面提示并载入默认值。规范化负责地址解析、IPv6 格式化、端口校验、例外清理和 Windows 代理字符串生成。

配置保存先规范化并编码，文件内容相同时跳过重复写入，否则在目标目录写入随机临时文件，同步并关闭后通过 Windows `MoveFileEx` 的替换与写透标志原子替换目标。校验或写入失败不直接截断已有配置。

Windows 后端通过 `x/sys/windows/registry` 操作 HKCU。开启代理前记录三个值是否存在及其内容，写入失败时恢复原值并删除本次新增值；回滚错误与原始错误共同报告。关闭只把 `ProxyEnable` 设为 0。写入后由单个后台任务依次调用 WinINet `InternetSetOptionW` 的 39、37 选项，至多合并保留一次后续通知。普通切换等待通知最多 250 ms，超时后提示已转入后台并回读；退出等待最多 3 秒，通知失败或超时则保留窗口。写入与回读保持串行，核对目标开关值，开启时同时核对服务器与例外字符串。

## 界面与生命周期

`main.go` 内嵌图标、许可证和第三方声明，使用 MyGo 单实例锁，正式与隔离版本使用不同名称，隔离版缺少测试环境开关时直接终止。启动时显示主窗口并读取当前代理状态，重复启动通过 `OnSecondInstance` 恢复并聚焦已有窗口。主窗口采用 `TitleBarHidden` 沉浸式标题栏，保留系统窗口控制按钮、边缘调整大小及拖动/双击交互；左侧使用 SVG 图标和软件名。

`internal/tray` 在独立锁定的 Windows 线程上维护隐藏窗口、托盘图标和右键菜单，通过 `Window.Update` 将动作投递给 MyGo。Explorer 重启时响应 `TaskbarCreated`，注册失败有限重试；不可用时显示主窗口并禁止隐藏。左键单击按 `GetDoubleClickTime` 延迟判定，双击取消待处理单击、忽略尾随抬键并打开主窗口。确认单击后先读取实时状态，忙碌时按点击次数奇偶合并，退出请求优先，操作异常时停止连锁操作并显示窗口。

`internal/uiapp` 通过信号和 Memo 管理输入草稿、已保存表单快照、状态、忙碌与弹窗。`ui.Watch` 跳过初始化，文本或端口变更在停止输入 300 ms 后自动保存，本地地址例外复选框立即触发。保存任务独立串行，将规范化配置写入文件，保存期间继续编辑时追加处理最新值，避免回写覆盖输入。保存失败单独提示。窗口及托盘开关只操作代理，开启使用当前有效表单，关闭无需校验配置。代理操作结果经 `Window.Update` 或 `ui.Context.Post` 回到主线程，代际编号拒绝过期结果。窗口按钮按显示动作执行，文字、颜色和禁用条件来自同一状态。启动读取一次状态，开关后回读或手动刷新，不定时轮询，重新打开窗口也不自动刷新。主内容区直接从代理状态开始，“关于”和“退出”位于底栏，版本号仅在“关于”弹窗显示。

`caption_windows.go` 通过 `SetWindowSubclass` 识别 MyGoCaption 子窗口处理右上角按钮抬键时同步发出的最小化和关闭事件，仅这些点击隐藏到托盘；任务栏最小化保留任务栏入口。升级 MyGo 时核对该子窗口与消息机制。窗口“退出”和托盘“退出”共用同一流程：先完成待保存修改，保存失败时提供放弃修改并退出或取消；退出前关闭代理、发送通知并回读确认，失败则保持程序运行。状态图标只反映读取到的启用手动代理状态。

主窗口操作、关于和退出弹窗均有稳定 `Element.Key`。`ui.NewTester` 测试以用户输入和点击覆盖主要交互与配置自动保存，同时检查未跟踪信号读取与静态 Effect。

## 构建与资源

`build.ps1` 核对版本及 `asInvoker` 清单，通过单个 `rsrc` 资源同时嵌入应用图标和 DPI/Windows 11 兼容清单。正式标签为 `mygo_noinspector,mygo_nowebview`，使用 `CGO_ENABLED=0`、Windows GUI 链接参数和 trimmed path 构建。

`e2e` 标签引入 MyGo automation 插件和带互斥保护的内存系统后端，该后端保留代理字符串并模拟开启、关闭和状态读取。构建脚本只给隔离测试包提供合成示例配置，正式包不复制示例或个人配置。

图标沿用原项目的应用、开启和关闭资产并强化小尺寸线条。标题栏使用 SVG 矢量源稿，窗口使用 256px PNG，托盘使用直接绘制的 32px 状态 PNG，避免 MyGo 在 Windows 上按 256px 创建托盘 HICON 后再由系统缩小。应用与状态 ICO 均逐尺寸生成，包含 16/20/24/32/48/64/128/256px，应用 16px 版本采用像素对齐细节；ICO 用于 Windows EXE 资源。README 截图只展示原生客户区，使用文档保留地址。

# 资料地图

```text
.
├── main.go                       # 应用入口、单实例、窗口和托盘
├── automation_e2e.go             # e2e 专用 automation 插件
├── test_backend_default.go       # 正式构建的测试后端空实现
├── test_backend_e2e.go           # 隔离内存系统后端
├── build.ps1                     # Windows x64 本地单 EXE 构建入口
├── go.mod / go.sum               # Go、MyGo 与构建工具版本
├── mygo.json                     # 应用名称、标识和版本
├── config.example.json           # 文档保留地址的合成配置示例
├── README.md                     # 普通用户使用与构建说明
├── AGENTS.md                     # 唯一项目记忆、架构与决策入口
├── LICENSE                       # CC BY-NC-SA 4.0 完整条款
├── THIRD_PARTY_NOTICES.md        # 第三方组件声明
├── docs/images/
│   └── main-window.png           # 不含系统标题栏的客户区截图
├── resources/
│   ├── app.manifest              # asInvoker、DPI 与 Windows 11 清单
│   ├── app-icon.svg / .png / .ico # 标题栏矢量源稿与应用图标
│   ├── proxy-on / proxy-off      # 开启与关闭的窗口状态图标（256px PNG / 多尺寸 ICO）
│   └── proxy-on-tray / proxy-off-tray # 开启与关闭的托盘专用图标（32px PNG）
└── internal/
    ├── buildinfo/                # 产品版本与构建标识
    ├── core/                     # 配置、Windows 注册表、WinINet 与回归测试
    ├── tray/                     # Windows 托盘消息循环、右键菜单和分发测试
    └── uiapp/                    # MyGo 信号、窗口交互与 UI 测试
```
