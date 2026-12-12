# 概况与交付

Windows 代理开关 v2.2.2 是原 PowerShell 项目的独立 Go + MyGo 原生 UI 重构版，原项目保持只读。应用面向 Windows 11，保存手动代理配置并切换当前用户系统代理，提供中文窗口、状态托盘、开机自启动、单实例唤醒和受保护退出。交付为 Windows x64 本地单 EXE 包，运行不依赖 PowerShell、Python、WebView2 或管理员权限。

项目使用 Go 1.27.4、MyGo v1.0.0-beta.12，许可证为 CC BY-NC-SA 4.0。版本由 `internal/buildinfo/VERSION` 与 `mygo.json` 共同记录，构建时同步核对应用清单。

# 规则与限制

- 项目记忆、架构、数据流和设计决策只在本文件维护，不另设独立架构、设计或项目记忆文件。
- 代理仅管理当前用户 `Internet Settings` 下的 `ProxyEnable`、`ProxyServer` 和 `ProxyOverride`；开机自启动仅管理当前用户 `Run` 下的 `WindowsProxySwitch` 字符串值。不管理 WinHTTP、PAC、自动检测设置，不检测代理服务可用性。
- 代理地址只接受 IPv4 或 IPv6，不接受域名、URL 或地址端口组合。例外条目去重不区分大小写，`<local>` 由本地地址开关统一生成。
- 实际配置保存在程序目录，公开示例为 `config.example.json`。保存要求目录可写，当前用户代理写入不需要管理员权限。
- 关闭代理只修改启用标志并保留其他设置；正常退出不是恢复启动前状态。强制结束进程或系统关机不能保证代理关闭。
- UI 自动化只能使用 `e2e` 构建与 `PROXY_SWITCH_UI_TEST=1` 同时启用的内存后端，不在测试中对真实注册表或系统代理执行写操作。正式构建不包含自动化插件和测试后端。
- 构建统一使用 `pwsh -NoProfile -File .\build.ps1`，只生成本地版本。构建后默认停止；只有明确要求时才运行隔离测试版本。
- 不修改原项目，不为测试构造无关 EXE，不执行真实代理联调后将其表述为隔离测试结果。

# 设计与决策

## 配置与系统边界

`internal/core` 定义配置、状态和系统后端。配置读取检查必需字段与 JSON 类型，缺失文件使用默认配置，损坏文件由界面提示并载入默认值。旧配置缺少 `AutoStart` 时默认关闭自启动，存在该字段时严格要求布尔值。规范化负责地址解析、IPv6 格式化、端口校验、例外清理和 Windows 代理字符串生成。

配置保存先规范化并编码，再在目标目录写入随机临时文件，同步并关闭后通过 Windows `MoveFileEx` 的替换与写透标志原子替换目标。校验或写入失败不直接截断已有配置。

Windows 后端通过 `x/sys/windows/registry` 操作 HKCU。开启代理前记录三个值是否存在及其内容，写入失败时恢复原值并删除本次新增值；回滚错误与原始错误共同报告。关闭只把 `ProxyEnable` 设为 0。写入后依次调用 WinINet `InternetSetOptionW` 的 39、37 选项，通知支持 WinINet 的应用刷新设置。界面操作后回读状态，开启时同时核对服务器与例外字符串。

开机自启动通过 HKCU `Software\Microsoft\Windows\CurrentVersion\Run` 的 `WindowsProxySwitch` 值注册，命令为带引号的程序绝对路径加 `--autostart`。`AutoStart` 随其他配置草稿一起保存；自启动偏好变化时先更新启动项，再保存配置，配置写入失败会恢复此前的启动项状态。

## 界面与生命周期

`main.go` 内嵌图标、许可证和第三方声明，选择正式或隔离后端，使用 MyGo 单实例锁，并创建窗口、托盘菜单和图标。普通重复启动通过 `OnSecondInstance` 显示并聚焦已有窗口；带 `--autostart` 的重复启动保持后台并在已有实例中应用已保存配置。主窗口采用 `TitleBarHidden` 应用内沉浸式标题栏，保留系统窗口控制按钮、窗口边缘调整大小及拖动/双击交互；标题栏左侧使用 SVG 矢量图标和软件名。

`internal/uiapp` 将包含 `AutoStart` 的输入草稿、已保存配置、当前系统状态、忙碌状态和弹窗状态保存在 MyGo 信号中。未保存状态由草稿与已保存配置的 Memo 派生。所有后台配置和系统操作先取得草稿快照，再通过 `ui.Context.Post` 回到主线程更新信号；代际编号拒绝过期状态结果。启动时读取一次初始状态，之后仅在开启或关闭代理后回读核对，或用户点击“刷新状态”时手动读取，不进行定时刷新；重新打开窗口也不自动刷新。主内容区顶部不重复显示软件图标、软件名或介绍，直接从代理状态开始；“关于”和“退出”入口位于底栏。主界面不显示软件版本号，版本号仅在“关于”弹窗显示。

带 `--autostart` 启动时使用 `WindowOptions.Hidden` 创建隐藏窗口。已保存配置启用自启动且读取有效时，后台直接调用开启操作并回读核对，不执行可能反向切换状态的 Toggle；成功时保持托盘运行，配置损坏、开启失败或状态不一致时显示主窗口和提示。窗口关闭或最小化只隐藏窗口，应用继续由托盘承载。窗口“退出”和托盘“退出”共用同一流程：有未保存修改时提供保存、不保存和取消；退出前关闭代理、发送通知并回读确认，失败则保持程序运行。状态图标只反映读取到的启用手动代理状态。

主窗口操作、自启动复选框、关于和退出弹窗均有稳定 `Element.Key`。`ui.NewTester` 测试以用户输入和点击覆盖主要交互与自启动保存，并以内存后端覆盖自动开启和启动项回滚，同时检查未跟踪信号读取与静态 Effect。

## 构建与资源

`build.ps1` 核对版本及 `asInvoker` 清单，通过单个 `rsrc` 资源同时嵌入应用图标和 DPI/Windows 11 兼容清单。正式标签为 `mygo_noinspector,mygo_nowebview`，使用 `CGO_ENABLED=0`、Windows GUI 链接参数和 trimmed path 构建。

`e2e` 标签引入 MyGo automation 插件和带互斥保护的内存系统后端；该后端保留代理字符串并模拟开启、关闭、状态读取和启动项设置。构建脚本只给隔离测试包提供合成示例配置，正式包不复制示例或个人配置。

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
    └── uiapp/                    # MyGo 信号、窗口交互与 UI 测试
```
