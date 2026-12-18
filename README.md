# RedDesk

使用 Go + Viva 构建的 Redmine 只读桌面客户端。支持 Linux x86_64。首次启动输入 HTTPS 实例地址和个人 API Key，可保留部署子路径。支持系统已信任的证书。仅通过 GET 读取数据，不跟随重定向。

## 使用

1. 登录后默认显示指派给自己的未关闭工单。点击列表项，查看描述、计划、自定义字段、变更与评论、父子任务、关联和附件信息。拖动分隔条调整宽度。专注阅读可收起列表。
2. 在顶部输入关键词并按回车。工单和 Wiki 分开搜索，默认覆盖当前类型的全部可见项目。勾选“保留筛选”继续套用项目和其他条件。输入正整数、#编号或当前实例的工单链接直达详情，忽略其他条件。
3. 左侧“筛选”可选择项目、状态、类型、优先级、指派给我、仅标题。点击“应用筛选”查询。Wiki 可以直接搜索，或选项目、清空关键词后应用以浏览目录。左侧第二个输入框只过滤已载入项目的标题、编号等摘要，不发请求。
4. 打开“预设”，为当前输入和条件命名保存。点击名称执行，支持改名和确认删除。预设是客户端本地配置，不改变 Redmine 服务器的保存查询。Linux 默认存储在 XDG_CONFIG_HOME 或 ~/.config 下的 reddesk 目录。每个账号使用独立的权限为 0600 的 JSON 文件。查询词为明文，不要在查询中放入密钥。
5. 搜索结果分页加载。全文检索先从服务端取得命中，再按条件查询工单摘要。计数中的“已查”表示已处理的服务端候选数量。一次最多连续检查 3 页无匹配候选，仍有数据可继续加载。结果更新过程中服务端分页可能变化，请刷新核对。

## v0.2.0 阅读与登录

工单描述、评论和 Wiki 支持 Markdown 与常用 Textile（标题、引用、粗体、代码和图片）。勾选「原文」查看和复制源文本。完整 Textile、Wiki 内链和附件另存为见[功能清单](TODO.md)。

- 图片支持 PNG、JPEG 和 GIF 首帧（16 MiB、1600 万像素以内）。正文按文件名匹配当前页面附件，不请求外站图片。更多图片可在「附件」中手动加载。
- 对 MP4、MOV、WebM、MKV、AVI 和 M4V（最多 128 MiB）选择「加载预览」查看首帧，再点「播放视频」用 FFplay 独立窗口播放。切换工单或页面会停止播放。需要安装 ffmpeg，具体编码支持取决于系统。
- 默认勾选「记住登录信息」。验证通过后，将实例地址和 API Key 一起存入桌面 Secret Service 密钥环。关闭窗口后下次自动连接，「断开」或认证失效会清除记录。环境变量启动不自动保存凭据。需要 libsecret-tools 或 Python 3、PyGObject 和 Secret 绑定。密钥环不可用时仅本次登录有效，不回退到明文文件。

## 桌面安装

Debian、Ubuntu 和 Linux Mint 的 amd64 用户可从 [Releases](https://github.com/pen-huo-long/reddesk/releases/latest) 下载 `.deb`，按[校验说明](docs/release.md)验证后双击安装。在应用菜单搜索 RedDesk 即可启动，也可在终端执行 `reddesk`。

系统安装由包管理器维护。升级时安装新版 `.deb`，无需手动卸载。希望直接在应用内替换程序的用户可选用解压到个人可写目录的 `.tar.gz`。

## 快速开始

当前支持 Linux x86_64。使用 Go 1.26.12、GNU Make、Bash 和 Viva v0.7.1。桌面运行需要 X11、XCB、Pango、Cairo 和中文字体。可设置 VIVA_SOFTWARE_RENDERING=1 使用软件渲染。

```sh
go mod download
make dev
```

默认演示连接进程内的模拟服务，无需账号。可以试搜 `#8042`，切换 Wiki 搜索“网络”，或保存一个预设后重新连接。

| 命令 | 数据来源 | Linux 配置目录名 |
|---|---|---|
| `make dev` | 本地合成数据 | reddesk-mock |
| `make dev-live` | 开发版，真实登录 | reddesk-dev |
| `make run` | 正式版，真实登录 | reddesk |

执行 `make build` 只构建 `bin/reddesk`。真实登录版本支持本机启动器传入 REDMINE_BASE_URL 与 REDMINE_API_KEY，密钥不能作为命令行参数传入。请勿将凭据写入命令历史。

执行 `make check` 运行不依赖真实账号的回归检查。详见[架构](docs/architecture.md)、[开发与测试](docs/development.md)和[打包发布](docs/release.md)。

## 更新

从 [GitHub Releases](https://github.com/pen-huo-long/reddesk/releases) 下载 Linux amd64 正式版。登录前后均可进入「关于」查看版本、更新说明和下载进度。正式版默认启动时检查最新版，可关闭检查、跳过某个版本或启用自动下载。检查使用独立的匿名 GitHub 请求，不传递 Redmine 凭据。开发版和模拟版关闭在线更新，本地快照只支持手动检查。

下载后，客户端校验 Ed25519 签名、版本和 SHA-256。选择「安装并重启」后替换当前程序，新进程未在 20 秒内发出界面就绪信号时尝试恢复旧版。已记住的账号重启后自动连接，本机预设保留。详见[发布与手动校验](docs/release.md)。
