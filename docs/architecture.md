# RedDesk 架构概览

| 路径 | 职责 |
|---|---|
| `cmd/reddesk` | 按构建标签选择正式、开发、模拟或 Viva 无头自动化入口，处理 `-version` 输出 |
| `cmd/reddesk-update` | 系统 `.deb` 提权升级助手，随包安装到 `/usr/lib/reddesk/reddesk-update` |
| `internal/buildinfo`、`internal/datadir` | 构建身份（release/dev/mock）、版本注入与跨平台配置目录隔离 |
| `internal/gitlab` | 单一 HTTPS GitLab v4 只读客户端（分支提取、短项目名自动解析、MR/流水线查询）及可选自定义 MR/测试接口 |
| `internal/workbench` | 严格独立于 Viva：`model.go`（会话与状态）、`tabs.go`（多标签页生命周期）、`dashboard.go`（工作台模块刷新）、`nav.go`（后退/前进历史）、`refs.go`（`#ID` 引用批量缓存）、`gitlab.go`（分支 MR/流水线异步拉取与 5 分钟聚合缓存）、`write.go`（评论/编辑/创建/工时/上传编排） |
| `internal/ui/model.go`、`window.go`、`titlebar.go` | Viva Delivery 桥接、无边框窗口与自定义标题栏、深浅色主题、快捷键调度与登录页 |
| `internal/ui/dashboard.go`、`time_entry_modal.go` | 12 列方格网格「我的工作台」、拖拽/缩放推挤编辑、全量分页任务模块与本周工时弹窗编辑/删除 |
| `internal/ui/search_page.go`、`issue_row.go`、`filters.go`、`presets.go` | 固定搜索视图（问题/Wiki 双分类）、紧凑动态列宽任务行、多选筛选芯片与本地预设管理 |
| `internal/ui/detail.go`、`comment.go`、`issue_edit.go`、`issue_create.go` | 统一可滚动详情与评论页、引用回复、工单编辑与冲突核对、新建工单/子任务与工时表单 |
| `internal/ui/gitlab_settings.go`、`gitlab_detail.go`、`gitlab_modal.go` | GitLab 极简设置页、分支 MR 内联与 GitLab 同款流水线图标、页内「相关的 MRs」与主子任务「关联 MR」聚合弹窗 |
| `internal/ui/rich.go`、`rich_editor.go`、`table_modal.go` | 纯 Textile 渲染（含彩色字体、表格、右置目录 `{{>toc}}`、内链、快链悬停卡片与分支状态链接）、三模式分屏同步编辑器与 4×4 可交互表格弹窗 |
| `internal/ui/assignee_picker.go`、`date_picker.go`、`media.go`、`browser.go`、`shortcuts.go` | 可搜索负责人选择器、交互式日历选择器、图片/视频预览、HTTPS 外链打开与导航快捷键 |
| `internal/ui/updates.go`、`components`、`theme` | 设置中心（更新/GitLab/关于）与更新弹窗、通用控件（含 `IconButton`/`LabelButton` 与稳定背景槽位）与深浅色配色 |
| `internal/redmine` | 单一 HTTPS 实例读写客户端：`client.go`、`search.go`、`media.go`、`time_entries.go`、`write.go`、`fixture.go`、`live_test.go` |
| `internal/store` | 按账号原子读写预设（`presets.go`）、工作台布局（`workspace.go`）、非敏感 GitLab 配置（`gitlab.go`），以及窗口状态（`window.go`）、更新重启标签页快照（`session_tabs.go`）与系统密钥环会话/令牌（`session*.go`） |
| `internal/updater` | 公开仓库版本检查、Ed25519 验签、`updates.json` 设置、便携版原子替换与 `.deb` 提权升级 |
| `tools/` | `mockserver`（回环 TLS 合成 Redmine 与 GitLab 服务）、`check-boundary.sh`、`changelog.sh`、`package.sh`、`deb.sh`、`sign.sh`、`version.sh` |

## 并发与数据流

所有界面与 `workbench.Model` 状态归窗口线程所有。后台任务只接收值快照与客户端接口，通过 Viva Delivery 将结果投递回窗口线程，落地前复核序号与当前连接实例。断开账号会取消上下文并使所有旧结果失效。

按职责拆分的异步通道包括：

- **连接与元数据**：连接校验、项目级选项（版本/类别/成员分页）及按项目+跟踪类型加载自定义字段（`connect`、`projectOpt`、`trackerOpt`）各自持有可取消 `context` 与递增序号。
- **双分类搜索与工作台模块**：「问题」「Wiki」两个 `SearchBucket` 以及每个工作台模块 `WidgetData` 各自维护独立任务状态与防重入序号；工作台非工时模块会自动翻页拉取全部匹配条目，本周工时模块按周一至周日范围请求工时记录。
- **标签页详情与引用缓存**：每个打开的 `Tab` 持有独立的详情加载上下文，切换标签页不中断已发请求，关闭或断开时取消。正文出现 `#ID`/`##ID` 工单快链时，经 `refs.go` 去重合并并批量补齐摘要缓存（`IssueRefs`），避免重复请求。
- **GitLab 关联与聚合缓存**：工单详情加载后异步提取分支并并发查询关联 MR 与各 MR 最新流水线状态（按 `Tab.gitlabTask` 序号校验落地）；「关联 MR」弹窗按主工单编号并发聚合主任务与子任务 MR，维护 5 分钟内存缓存并支持认证错误（`401`/`403`/`404`）快速中止；短项目名解析结果按客户端实例缓存。
- **头像与媒体**：右上角用户头像经同源路径异步加载；图片与视频仅在页面可见或按需展开时通过附件编号读取，采用有界全局 LRU 位图缓存，切换或关闭页面时释放视频字节并取消读取。
- **写入与附件上传**：附件先上传至 `uploads.json` 获取临时 token，再随评论、编辑或创建请求提交；提交期间通过防重入状态防止重复发送。编辑工单使用差量 `PUT`，在写入前复核服务端 `updated_on` 实现并发冲突检测（冲突时返回 `ConflictError` 并携带最新工单内容）；提交成功后刷新对应详情与工作台相关模块。

## 安全与持久化边界

- **同源与传输安全**：Redmine 与 GitLab 主地址均仅接受 HTTPS 实例地址（可含部署子路径），各自 API Key / PAT 仅随请求发往对应同源目标，禁止跟随重定向，不向搜索结果或文档中的任意外链发送凭据。可选的自定义测试任务接口为只读 GET 且不发送任何凭据。外部浏览器打开链接前仅放行安全 HTTPS URL。
- **大小上限**：Redmine API JSON 读取上限 24 MiB；GitLab API 响应上限 16 MiB；自定义测试接口上限 8 MiB；图片预览上限 16 MiB（1600 万像素）；视频预览上限 128 MiB；单附件上传上限 50 MiB。
- **本地持久化**：均位于配置目录（Linux 为 `$XDG_CONFIG_HOME/{reddesk,reddesk-dev,reddesk-mock}`）并通过临时文件原子替换写入：
  - `{sha256(base/user)}.json`：按账号隔离的本地预设（权限 `0600`）。
  - `{sha256(base/user)}-workspace.json`：按账号隔离的 12 列工作台网格布局。
  - `{sha256(base/user)}-gitlab.json`：按账号隔离的非敏感 GitLab 配置（权限 `0600`，不含令牌）。
  - `updates.json`：更新设置与深浅色主题偏好。
  - 窗口尺寸位置与更新重启一次性标签页快照（读取后立即清除）。
- **凭据存储**：Linux 登录会话与 GitLab PAT 优先使用 `secret-tool`，缺失时回退到 Python `Secret`（`gi`）绑定，分别按 `buildinfo.Profile` 与 `buildinfo.Profile:gitlab:<accountKey>` 隔离，不回退明文文件。

## 更新与发布边界

`internal/updater` 独立匿名访问固定的公开 GitHub 仓库，不传递 Redmine 或 GitLab 凭据。仅接受较新的稳定语义化版本，统一校验 `SHA256SUMS` 与其 Ed25519 签名 `SHA256SUMS.sig`。客户端在启动时及默认每小时后台定时检查更新，有新版时通过 Delivery 更新标题栏高亮徽标与设置/更新弹窗（展示 `CHANGELOG.md` 提取的完整 Markdown 说明）。

- **Linux 便携版**：仅读取归档内预期路径的普通程序文件，通过同文件系统临时文件和原子重命名替换；新进程在 20 秒内未发出就绪信号时尝试恢复旧版。
- **Linux 系统 `.deb` 版**：按 `/usr/bin/reddesk` 路径选择 `.deb`。用户确认后经 `pkexec` 启动 `/usr/lib/reddesk/reddesk-update`（无 setuid 位）；助手仅接收目标版本号与标准输入中的签名及包数据，独立验签并校验包名、版本与架构后，在私有临时目录构造离线 APT `sources.list` 交由 APT 升级。
- **Windows 便携版**：提供 x86_64 `.zip` 产物，客户端支持检测新版本并引导前往发布页下载更新。
