package ui

import (
	"context"
	"fmt"
	"os"
	"runtime"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/buildinfo"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/updater"
)

type updates struct {
	ctx                             context.Context
	post                            func(func()) bool
	open, busy, installing, started bool
	settings                        updater.Settings
	release                         updater.Release
	status                          string
	deb                             bool
	payload                         []byte
}

func (u *updates) supported() bool {
	return buildinfo.Profile == "reddesk" && runtime.GOOS == "linux" && runtime.GOARCH == "amd64"
}

func (u *updates) init() {
	if u.started {
		return
	}
	u.started = true
	updater.Ready()
	if !u.supported() {
		return
	}
	u.deb = updater.SystemInstall()
	u.settings = updater.Load()
	if !u.settings.Manual && buildinfo.Version != "snapshot" {
		u.check(false)
	}
}

func (u *updates) check(manual bool) {
	if u.busy {
		return
	}
	u.busy = true
	u.status = "正在检查更新…"
	go func() {
		r, err := updater.Latest(u.ctx, u.deb)
		u.post(func() {
			u.busy = false
			if err != nil {
				u.status = err.Error()
				return
			}
			u.release = r
			u.payload = nil
			switch {
			case r.Tag == "":
				u.status = "暂无已发布的正式版"
			case buildinfo.Version == "snapshot":
				u.status = "本地构建请手动下载正式版"
			case !updater.Newer(r.Tag, buildinfo.Version):
				u.status = "当前已是最新版本"
			case !manual && r.Tag == u.settings.Skip:
				u.status = "已跳过此版本"
			default:
				u.open = true
				u.status = "发现新版本"
				if u.settings.AutoDownload {
					u.download()
				}
			}
		})
	}()
}

func (u *updates) download() {
	r := u.release
	u.busy = true
	u.status = "正在验证发布签名…"
	go func() {
		payload, err := r.Download(u.ctx, buildinfo.Version, func(n int64) {
			u.post(func() { u.status = fmt.Sprintf("正在下载并校验… %d%%", 100*n/r.Size) })
		})
		u.post(func() {
			u.busy = false
			if err != nil {
				u.status = err.Error()
				return
			}
			u.payload = payload
			u.status = "签名与校验通过，已记住的账号将在重启后自动连接"
		})
	}()
}

func (u *updates) install() {
	u.busy = true
	u.installing = true
	u.status = "正在启动新版…"
	if u.deb {
		u.status = "请在系统窗口授权，安装完成后将重启…"
	}
	r, payload := u.release, u.payload
	go func() {
		if err := r.Install(payload); err != nil {
			u.post(func() { u.busy = false; u.installing = false; u.status = err.Error() })
			return
		}
		os.Exit(0)
	}()
}

func (u *updates) save() {
	if err := u.settings.Save(); err != nil {
		u.status = "无法保存更新设置"
	}
}

func (u *updates) view() {
	v.Column().Fill().Items(v.Center).Justify(v.Center).Background(theme.Faint).Children(func() {
		v.Column().Width(640).Pad(24).Radius(12).Gap(14).Background(theme.White).Children(func() {
			components.Row(func() {
				components.Title("关于与更新")
				v.Spacer()
				if v.Button("返回").Ghost().Disabled(u.installing).Clicked() {
					u.open = false
				}
			})
			v.Text(buildinfo.Title + " · " + buildinfo.Version)
			if !u.supported() {
				components.Small("开发、模拟及不支持的平台已关闭在线更新")
				return
			}
			if u.deb {
				components.Small("系统安装 · 自动下载后仍需确认，管理员授权由系统处理")
			}
			before := u.settings
			auto := !before.Manual
			components.Row(func() {
				v.Checkbox(&auto, "启动时检查更新")
				v.Checkbox(&u.settings.AutoDownload, "自动下载已签名的新版")
			})
			u.settings.Manual = !auto
			if before != u.settings {
				u.save()
			}
			if r := u.release; r.Tag != "" {
				v.Text(fmt.Sprintf("最新版本 %s  ·  %.1f MiB", r.Tag, float64(r.Size)/(1<<20))).Bold()
				if r.Notes != "" {
					v.Paragraph(r.Notes, 6).FillWidth()
				}
			}
			v.Wrap(u.status).FillWidth().Color(theme.Accent)
			components.Row(func() {
				if v.Button("检查更新").Outline().Disabled(u.busy).Clicked() {
					u.check(true)
				}
				if updater.Newer(u.release.Tag, buildinfo.Version) && !u.busy {
					if components.Secondary("跳过此版本") {
						u.settings.Skip = u.release.Tag
						u.save()
						u.open = false
					}
					if components.Secondary("稍后") {
						u.open = false
					}
					v.Spacer()
					if u.payload == nil {
						if v.Button("下载更新").Clicked() {
							u.download()
						}
					} else {
						label := "安装并重启"
						if u.deb {
							label = "授权安装并重启"
						}
						if v.Button(label).Clicked() {
							u.install()
						}
					}
				}
			})
			components.Small("手动下载 · " + updater.Releases)
			if components.Secondary("复制下载地址") {
				if v.SetClipboardText(updater.Releases) != nil {
					u.status = "无法访问剪贴板"
				} else {
					u.status = "已复制下载地址"
				}
			}
		})
	})
}
