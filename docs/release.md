# Linux / Windows amd64 发布与 macOS 预览包

`main` 每次推送通过 CI 后生成 14 天有效的预览包（Linux 便携版 `.tar.gz` 与 `.deb`）。预览版显示 `snapshot`，不会自动覆盖正式安装。PR 只做检查。

## macOS 预览包

独立的 `macOS` 工作流在 Apple Silicon 和 Intel 运行器上分别构建原生应用。推送到 `main`、推送版本标签或在 Actions 中手动运行时，工作流上传两份 Artifact，保留 14 天。PR 只构建验证。分支构建使用 `snapshot`，标签构建使用 `vX.Y.Z`。发布者核对标签指向的提交、工作流与两份 DMG 后，在本地使用发布密钥对独立的 `SHA256SUMS-macos` 签名，再将镜像、清单和签名附加到对应 Release。

从 Release 下载对应的 DMG、`SHA256SUMS-macos` 和 `SHA256SUMS-macos.sig`。使用可信的发布公钥与 OpenSSL 3 验签，再核对所选文件的 SHA-256。以下示例适用于 M 系列，Intel 用户将 `arm64` 改为 `amd64`。

```sh
openssl pkeyutl -verify -rawin -pubin -inkey release.pub -in SHA256SUMS-macos -sigfile SHA256SUMS-macos.sig
grep 'macos-arm64.dmg$' SHA256SUMS-macos | shasum -a 256 -c -
```

如需从 Actions 试用分支构建，在“关于本机”中查看芯片，M 系列下载 `reddesk-macos-arm64`，Intel 下载 `reddesk-macos-amd64`。解压后在对应目录运行 `shasum -a 256 -c *.dmg.sha256` 检查文件完整性。校验文件与镜像来自同一次构建，不能独立验证发布者身份。打开 DMG，将 RedDesk 拖入 Applications。

应用使用 ad hoc 签名，未使用 Developer ID 签名，也未经 Apple 公证，Gatekeeper 可能阻止首次启动。当前 macOS 版需手动更新，未接入系统钥匙串，登录信息和 GitLab 令牌仅在当前会话生效。

在 Mac 上本地构建需安装 Xcode 命令行工具和 `go.mod` 指定的 Go。执行 `make package-macos`，在 `dist/` 下生成当前 Go 主机架构的 DMG 和校验文件。打包会检查架构、应用签名、版本输出和镜像完整性。

## 发布正式版

在干净的 Linux amd64 检出中使用 `go.mod` 指定的 Go 版本、GNU tar、gzip、zip、dpkg-deb、OpenSSL 3 和 Git。先确认 `main` 的 CI 通过，核对提交、版本、依赖许可，并在 `CHANGELOG.md` 中添加对应的 `## [vX.Y.Z]` 章节（包含实际更新说明且非空）。签名者在仓库外保管匹配 `internal/updater/release.pub` 的 Ed25519 私钥。

```sh
bash tools/changelog.sh vX.Y.Z
make check
make release-tag VERSION=vX.Y.Z SIGNING_KEY_FILE=/path/to/private-key.pem
git push origin refs/tags/vX.Y.Z
```

版本必须使用 `v` 和三段无前导零的数字。`release-tag` 在本机重建 Linux 便携版、`.deb` 与 Windows amd64 便携 `.zip`，统一生成 `SHA256SUMS` 并以 Ed25519 私钥签名验签后写入附注标签；它不会推送。

GitHub Actions 接收标签后独立重建、验证签名，并调用 `tools/changelog.sh "$VERSION"` 自动提取 `CHANGELOG.md` 中对应章节作为 Release 正文（未找到或为空时回退 `--generate-notes`），最后发布全部安装包以及统一的 `SHA256SUMS` 和 `SHA256SUMS.sig`。普通轻量标签、签名错误和构建差异都会阻止发布。若需对已有签名标签重试发布，可在 GitHub Actions 中通过 `workflow_dispatch` 指定 `version` 触发。

签名私钥无需上传，仓库仅保存公钥。私钥应另行安全备份，换钥须考虑旧客户端的信任链。

Linux 和 Windows 正式打包禁用 CGO 和 VCS 路径信息，固定归档排序、时间、所有权和权限。便携归档仅包含正式版程序、`README.md`、Go 与链接模块的许可和声明。运行 `make package` 可生成不发布的本地快照。

## 手动校验

从可信来源取得发布公钥 `release.pub`。在所选安装包与 `SHA256SUMS`、`SHA256SUMS.sig` 所在目录运行以下命令：

```sh
openssl pkeyutl -verify -rawin -pubin -inkey release.pub -in SHA256SUMS -sigfile SHA256SUMS.sig
sha256sum -c --ignore-missing SHA256SUMS
```

两项都成功后，Linux Debian/Ubuntu 用户可双击安装 `.deb`，或执行 `sudo apt install ./reddesk_<version>_amd64.deb`；便携版（Linux `.tar.gz` / Windows `.zip`）请解压到本人可写的独立目录。Linux 便携版更新只替换可执行文件，需要更新随包文档时重新解压；Windows 版检测到新版本时可前往发布页手动下载替换。

## Debian 包

`make deb VERSION=vX.Y.Z` 复用同一次构建的便携版程序和许可文件，生成带应用菜单和 SVG 图标的 amd64 安装包（省略版本时为 `0~snapshot`），无需 root 权限。安装位置为 `/usr/bin/reddesk`，升级助手位于 `/usr/lib/reddesk/reddesk-update`（无 setuid 位，权限 `755`）。包内推荐安装 `fonts-noto-cjk`、`ffmpeg`、`libsecret-tools`。

使用桌面 polkit 授权后可在客户端内通过独立离线 APT `sources.list` 完成升级，也可使用系统包管理器更新或卸载。用户配置保留在各自的配置目录。

> 升级提示：从 `v0.2.3` 及更早的 Debian 系统包升级时，需先手动执行一次 `sudo apt install ./reddesk_<version>_amd64.deb` 以替换 `/usr/lib/reddesk/reddesk-update`（修复早期离线 APT 升级问题），此后版本即可正常在应用内升级。
