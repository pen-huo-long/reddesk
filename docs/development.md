# 开发与测试

在模块根目录执行 `make`。依赖由 `go.mod` 和 `go.sum` 锁定。构建默认使用 24 路并发，可通过 `make JOBS=8 check` 等命令调整。Makefile 禁用外部 `go.work` 和继承的 `GOFLAGS`，防止本机替换或标签进入构建。首次下载依赖需要访问模块源。

| 命令 | 构建标签 | 产物 / 作用 |
|---|---|---|
| `make build` | 默认 | `bin/reddesk`（release，`CGO_ENABLED=0`） |
| `make dev-build` | `dev` | `bin/reddesk-dev` |
| `make mock-build` | `dev mock` | `bin/reddesk-mock` |
| `make head` | `dev mock vivahead` | `bin/reddesk-head` |
| `make package` | 默认 | 在 `dist/` 生成 Linux 便携 `.tar.gz` |
| `make deb` | 默认 | 复用便携包产物生成 `.deb` |

用 `-version` 查看身份和版本。Linux 下三个配置目录分别为 `$XDG_CONFIG_HOME/{reddesk,reddesk-dev,reddesk-mock}`，未设置时采用 `~/.config`。模拟版忽略真实连接参数，断开后只允许重新连接示例。模拟与自动化共用模拟身份，自动化测试另设临时配置根目录。

## 验证

- `make test` / `make race`：执行常规与竞态单元测试。覆盖读写客户端（校验错误、并发冲突检测、成员分页、动态自定义字段、工时解析与提交）、GitLab 客户端（分支提取、短项目名自动解析、MR/流水线查询、导出格式化与禁用重定向）、工作台 12 列网格与缩放推挤算法、编辑器双向同步滚动、Textile 渲染与媒体解码、配置目录隔离、便携版更新与 `.deb` 升级助手等。运行模拟 HTTPS 服务需允许监听本机回环端口。
- `make headless`：在内存中启动 Viva 页面，无需桌面、真实凭据或外部服务，覆盖以下端到端交互：
  - 自定义标题栏、常驻工作台与 12 列网格模块；
  - 双分类搜索、筛选与预设（排序、复制、快捷切换、滚动位置恢复）；
  - 多标签页生命周期、固定、恢复与右键清理；
  - 统一详情与评论页、Textile 表格/快链/后退导航；
  - 设置中心（更新徽标与定时更新检测、GitLab 集成测试连接）；
  - GitLab 分支 MR 内联、GitLab 同款流水线状态图标与主子任务「关联 MR」聚合弹窗（筛选、分组、二级导出）；
  - 评论预览/上传/提交、编辑工单并发冲突检测、登记工时、新建工单与子任务。
- `make head` 后执行 `VIVA_HEADLESS=1 ./bin/reddesk-head` 可使用 Viva 行协议调试，手动调试时可指定独立的 `XDG_CONFIG_HOME`。
- `make check`：依次检查格式、仓库边界、依赖方向、静态分析、竞态测试、开发版测试、无头交互、Linux 四种构建与 Windows amd64 交叉编译校验，以及 `go mod verify`。竞态检测需要可用的 C 编译器。CI 在 `main` 推送和 PR 时执行同一命令。
- `make boundary`：检查 Git 已跟踪和未忽略文件中的私有目录、敏感文件名和符号链接，同时校验 `internal/workbench` 与正式版依赖边界。提交前仍需人工审阅差异，文件名检查无法识别源码内误写的值。
- `bash tools/changelog.sh vX.Y.Z`：本地验证 `CHANGELOG.md` 中指定版本章节是否能被发布流水线正确提取且非空。

## 性能回归

在模块目录执行 `make bench`。每项运行三轮，比较同一环境中每组的中位数。常规 CI 不以耗时作为通过条件。

- `BenchmarkColdLocalFilter` 包含从未索引的 5,000 行构建索引的成本。`BenchmarkLocalFilter` 在同一结果集交替输入两个全匹配关键词，首次索引成本摊入所有迭代。
- `BenchmarkRichText` 使用重复行，`BenchmarkUniqueRichText` 每行使用不同工单号和内容。两者测量引用提取、分段和标记转换，不包括排版和绘制。
- `BenchmarkMediaCacheHits` 轮流访问 4,096 张已缓存的小位图，测量查找和更新最近使用顺序的成本。
- `BenchmarkDecodeLargePNG` 测量 4000×4000 透明 PNG 的解码与缩放，不计编码和下载。B/op 表示每次操作累计分配的字节数，不能直接换算为进程常驻内存。
- `make headless` 中的 `TestLongHistoryJump` 用 1,000 条评论检查跨区间跳转和文档缓存回收。

## 可选真实只读测试

仅在已获许可的实例上，由启动器提供 `REDMINE_BASE_URL`、`REDMINE_API_KEY` 和 `REDDESK_LIVE=yes`，执行 `go test -p 24 -tags live -count=1 -run '^TestLive$' ./internal/redmine`。测试假定账号有未关闭工单，且工单与 Wiki 标题中可搜索到 `backup`。常规验证和发布均不启用 `live`。
