# Linux / Windows amd64 发布

`main` 每次推送通过 CI 后生成 14 天有效的预览包（Linux 便携版 `.tar.gz` 与 `.deb`）。预览版显示 `snapshot`，不会自动覆盖正式安装。PR 只做检查。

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

正式打包禁用 CGO 和 VCS 路径信息，固定归档排序、时间、所有权和权限。便携归档仅包含正式版程序、`README.md`、Go 与链接模块的许可和声明。运行 `make package` 可生成不发布的本地快照。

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
