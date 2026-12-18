# RedDesk 开发约定

- 在模块根目录执行 make dev 和 make check。默认使用 24 路 Go 并发，可用 JOBS 调整。
- 常规测试使用合成数据和临时配置。不要提交实例地址、真实响应、账号、凭据、个人预设或本机工具链路径。
- internal/workbench 管理会话与请求状态，保持独立于 Viva。界面状态归 internal/ui，网络访问归 internal/redmine，持久化归 internal/store。
- 保持客户端只读。模拟服务限 dev + mock，自动化入口额外要求 vivahead。变更构建边界后检查 make package 的归档清单。
