# Linux amd64 发布

main 每次推送通过 CI 后生成 14 天有效的预览包。预览版显示 snapshot，不会自动覆盖正式安装。PR 只做检查。

## 发布正式版

在干净的 Linux amd64 检出中使用 go.mod 指定的 Go 版本、GNU tar、gzip、OpenSSL 3 和 Git。先确认 main 的 CI 通过，核对提交、版本、依赖许可和变更说明。签名者在仓库外保管匹配 internal/updater/release.pub 的 Ed25519 私钥。

```sh
make check
make release-tag VERSION=v0.1.0 SIGNING_KEY_FILE=/path/to/private-key.pem
git push origin refs/tags/v0.1.0
```

版本必须使用 v 和三段无前导零的数字。release-tag 在本机重建归档、签名 SHA-256 文件、验签，然后将签名写入附注标签。它不会推送。GitHub Actions 接收标签后独立重建、验证签名并发布归档、校验文件和签名。普通轻量标签、签名错误和构建差异都会阻止发布。签名私钥无需上传，仓库仅保存公钥。私钥应另行安全备份，换钥须考虑旧客户端的信任链。

正式打包禁用 CGO 和 VCS 路径信息，固定归档排序、时间、所有权和权限。仅包含正式版程序、README、Go 与链接模块的许可和声明。运行 `make package` 可生成不发布的本地快照。

## 手动校验

从可信来源取得发布公钥。在下载的三个附件所在目录运行以下命令，按实际版本替换文件名。

```sh
file=reddesk-v0.1.0-linux-amd64.tar.gz
openssl pkeyutl -verify -rawin -pubin -inkey release.pub -in "$file.sha256" -sigfile "$file.sha256.sig"
sha256sum -c "$file.sha256"
```

两项都成功后再解压。建议安装到本人可写的独立目录。客户端更新只替换可执行文件，需要更新随包文档时重新解压。安装目录不支持硬链接或不可写时请手动更新。
