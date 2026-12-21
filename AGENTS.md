# RedDesk 开发约定

- 在模块根目录执行 `make dev`、`make check`、`make headless`、`make deb`。默认使用 24 路 Go 并发，可用 `JOBS` 调整。
- 常规测试使用合成数据和临时配置。不要提交实例地址、真实响应、账号、凭据、个人预设或本机工具链路径。
- `internal/workbench` 管理会话、多标签页、工作台、搜索、引用缓存与写入编排，严格独立于 Viva。界面交互、富文本渲染与编辑归 `internal/ui`；单一 HTTPS 实例的读写与媒体访问归 `internal/redmine`（同源校验、不跟随重定向、编辑工单前执行并发冲突检测）；按账号持久化的预设、工作台网格布局与桌面密钥环会话归 `internal/store`。
- 构建标签按 `default`（release，`CGO_ENABLED=0`）、`dev`、`dev mock`、`dev mock vivahead`、`live` 隔离。模拟服务限 `dev + mock`，自动化入口额外要求 `vivahead`，`live` 仅限可选真实只读测试（常规与发布禁用）。变更构建边界后检查 `make package` 的归档清单。
- 发布正式版前，在 `CHANGELOG.md` 中维护对应的 `## [vX.Y.Z]` 章节，供 `tools/changelog.sh` 与 GitHub Release 流水线自动提取发布说明。
