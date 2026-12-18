# 开发与测试

在模块根目录执行 make。依赖由 go.mod 和 go.sum 锁定。构建默认使用 24 路并发，可通过 `make JOBS=8 check` 等命令调整。Make 禁用外部 go.work 和继承的 GOFLAGS，防止本机替换或标签进入构建。首次下载依赖需要访问模块源。

| 命令 | 构建标签 | 产物 |
|---|---|---|
| make build | 默认 | bin/reddesk |
| make dev-build | dev | bin/reddesk-dev |
| make mock-build | dev mock | bin/reddesk-mock |
| make head | dev mock vivahead | bin/reddesk-head |

用 `-version` 查看身份和版本。Linux 下三个配置目录分别为 `$XDG_CONFIG_HOME/{reddesk,reddesk-dev,reddesk-mock}`，未设置时采用 ~/.config。模拟版忽略真实连接参数，断开后只允许重新连接示例。模拟与自动化共用模拟身份，自动化测试另设临时配置根目录。

## 验证

- `make test` 执行常规测试。运行模拟 HTTPS 服务需允许监听本机回环端口。
- `make headless` 在内存里启动 Viva 页面，验证详情、翻页、保存与应用预设、断开重连，并测试模拟工单和 Wiki 搜索。无需桌面、真实凭据或外部服务。
- `make head` 后执行 `VIVA_HEADLESS=1 ./bin/reddesk-head` 可使用 Viva 行协议。手动调试时可指定独立的 XDG_CONFIG_HOME。
- `make check` 检查格式、仓库边界、依赖方向、静态分析、常规测试与竞态、开发版测试、无界面交互、四种构建和模块校验。竞态检测需要可用的 C 编译器。CI 在 main 推送和拉取请求时执行同一命令。
- `make boundary` 检查 Git 已跟踪和未忽略文件中的私有目录、敏感文件名和符号链接。它也检查 workbench 和正式版的依赖。提交前还需人工审阅差异，文件名检查无法识别写进源码的敏感值。

## 可选真实只读测试

仅在已获许可的实例上，由本机启动器提供 REDMINE_BASE_URL、REDMINE_API_KEY 和 REDDESK_LIVE=yes，执行 `go test -p 24 -tags live -count=1 -run '^TestLive$' ./internal/redmine`。测试假定账号有未关闭工单，且工单与 Wiki 标题中可搜索到 backup。常规验证和发布均不启用 live。
