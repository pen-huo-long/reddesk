package ui

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	md "github.com/vivaui/viva/ui/markdown"

	"reddesk/internal/buildinfo"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
	"reddesk/internal/updater"
)

const defaultUpdateCheckInterval = time.Hour

type updates struct {
	ctx                       context.Context
	post                      func(func()) bool
	settingsOpen              bool
	settingsTab               string
	modalOpen                 bool
	busy, installing, started bool
	settings                  updater.Settings
	release                   updater.Release
	status                    string
	deb                       bool
	payload                   []byte
	changelogDoc              md.State
	changelogTag              string
	fetchLatest               func(context.Context, bool) (updater.Release, error)
	currentVersion            string
	allowInMock               bool
	checkInterval             time.Duration
	beforeInstall             func()
	onAutoRefreshChange       func(time.Duration)
}

func (u *updates) supported() bool {
	return buildinfo.Profile == "reddesk" && runtime.GOARCH == "amd64" && (runtime.GOOS == "linux" || runtime.GOOS == "windows")
}

func (u *updates) canInstall() bool {
	return buildinfo.Profile == "reddesk" && runtime.GOOS == "linux" && runtime.GOARCH == "amd64"
}

func (u *updates) version() string {
	if u.currentVersion != "" {
		return u.currentVersion
	}
	return buildinfo.Version
}

func (u *updates) hasUpdate() bool {
	return u.release.Tag != "" && updater.Newer(u.release.Tag, u.version())
}

func (u *updates) showBadge() bool {
	return u.hasUpdate() && u.release.Tag != u.settings.Skip
}

func (u *updates) init() {
	if u.started {
		return
	}
	u.started = true
	if u.settingsTab == "" {
		u.settingsTab = "updates"
	}
	updater.Ready()
	if !u.supported() && !u.allowInMock {
		return
	}
	if u.supported() {
		u.deb = updater.SystemInstall()
	}
	u.settings = updater.Load()
	if !u.settings.Manual && u.version() != "snapshot" {
		u.check(false)
	}
	u.startPeriodicCheck()
}

func (u *updates) startPeriodicCheck() {
	if u.ctx == nil {
		return
	}
	interval := u.checkInterval
	if interval <= 0 {
		interval = defaultUpdateCheckInterval
	}
	ctx := u.ctx
	post := u.post
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if post == nil {
					continue
				}
				post(func() {
					if !u.settings.Manual && !u.busy && !u.installing && u.payload == nil && !u.modalOpen && u.version() != "snapshot" {
						u.check(false)
					}
				})
			}
		}
	}()
}

func (u *updates) check(manual bool) {
	if u.busy {
		return
	}
	u.busy = true
	u.status = "正在检查更新…"
	fetcher := u.fetchLatest
	if fetcher == nil {
		fetcher = updater.Latest
	}
	ver := u.version()
	go func() {
		r, err := fetcher(u.ctx, u.deb)
		u.post(func() {
			u.busy = false
			if err != nil {
				if manual || !u.hasUpdate() {
					u.status = err.Error()
				}
				return
			}
			u.release = r
			u.payload = nil
			switch {
			case r.Tag == "":
				u.status = "暂无已发布的正式版"
			case ver == "snapshot":
				u.status = "本地构建请手动下载正式版"
			case !updater.Newer(r.Tag, ver):
				u.status = "当前已是最新版本"
			case !manual && r.Tag == u.settings.Skip:
				u.status = "已跳过此版本 " + r.Tag
			default:
				u.status = "发现新版本 " + r.Tag
				if u.settings.AutoDownload && (u.canInstall() || u.allowInMock) {
					u.download()
				}
			}
		})
	}()
}

func (u *updates) download() {
	r := u.release
	ver := u.version()
	u.busy = true
	u.status = "正在验证发布签名…"
	go func() {
		payload, err := r.Download(u.ctx, ver, func(n int64) {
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
	if u.beforeInstall != nil {
		u.beforeInstall()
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

func (u *updates) changelogView(notes string) {
	if strings.TrimSpace(notes) == "" {
		components.Small("本次发布未附带更新说明")
		return
	}
	if u.changelogTag != u.release.Tag || u.changelogDoc.Source != notes {
		u.changelogTag = u.release.Tag
		u.changelogDoc.Source = notes
		u.changelogDoc.Style = md.Style{Size: 14, LineHeight: 22}
		u.changelogDoc.Look = richMarkdownLook(theme.GfxTheme())
		u.changelogDoc.Relayout()
	} else {
		u.changelogDoc.Look = richMarkdownLook(theme.GfxTheme())
	}
	v.Scroll().MaxHeight(340).FillWidth().AlwaysScrollbars().Background(theme.Faint).Radius(8).Pad(12).Children(func() {
		h := max(float32(48), u.changelogDoc.Height())
		box := md.View("更新日志", &u.changelogDoc).FillWidth().Height(h).Shrink(0)
		box.HitWith(box.N().ID, "更新日志", gfx.HitOptions{
			Role:   gfx.RoleGroup,
			Cursor: gfx.PointerCursorText,
		}).DrawOver(func(d *v.DrawContext) {
			if max(float32(48), u.changelogDoc.Height()) != h {
				d.Frame.RequestRelayout()
			}
		})
	})
}

func (u *updates) updateActions(inModal bool) {
	if !u.hasUpdate() {
		return
	}
	components.Row(func() {
		if !u.busy {
			if components.Secondary("跳过此版本") {
				u.settings.Skip = u.release.Tag
				u.save()
				u.status = "已跳过此版本 " + u.release.Tag
				if inModal {
					u.modalOpen = false
				}
			}
			if inModal {
				if components.Secondary("稍后提醒") {
					u.modalOpen = false
				}
				if components.Secondary("打开更新设置") {
					u.modalOpen = false
					u.settingsOpen = true
					u.settingsTab = "updates"
				}
			}
		}
		v.Spacer()
		if !u.busy {
			if !u.canInstall() && !u.allowInMock {
				if components.Hand(v.Button("前往发布页下载")).Clicked() {
					_ = openExternalURL(updater.Releases)
				}
			} else if u.payload == nil {
				if components.Hand(v.Button("下载更新")).Clicked() {
					u.download()
				}
			} else {
				label := "安装并重启"
				if u.deb {
					label = "授权安装并重启"
				}
				if components.Hand(v.Button(label)).Clicked() {
					u.install()
				}
			}
		}
	})
}

func (u *updates) updateModalView() {
	v.Column().Fill().Items(v.Center).Justify(v.Center).Background(theme.Faint).Children(func() {
		v.Column().Width(700).Pad(24).Radius(12).Gap(14).Background(theme.White).Border(1, theme.Border).Children(func() {
			components.Row(func() {
				v.Text("发现新版本").FontSize(20).Bold().Color(theme.Success)
				v.Spacer()
				if components.Hand(v.Button("关闭").Ghost().Disabled(u.installing)).Clicked() {
					u.modalOpen = false
				}
			})
			r := u.release
			if r.Tag != "" {
				v.Text(fmt.Sprintf("当前版本 %s  →  最新版本 %s  ·  %.1f MiB", u.version(), r.Tag, float64(r.Size)/(1<<20))).Bold()
				u.changelogView(r.Notes)
			}
			if u.status != "" {
				v.Wrap(u.status).FillWidth().Color(theme.Accent)
			}
			u.updateActions(true)
			v.Divider()
			components.Row(func() {
				components.Small("手动下载 · " + updater.Releases)
				v.Spacer()
				if components.Secondary("复制下载地址") {
					if v.SetClipboardText(updater.Releases) != nil {
						u.status = "无法访问剪贴板"
					} else {
						u.status = "已复制下载地址"
					}
				}
			})
		})
	})
}

func (u *updates) settingsView(renderGitLab, renderLinks func()) {
	if u.settingsTab == "" {
		u.settingsTab = "updates"
	}
	v.Column().Fill().Items(v.Center).Justify(v.Center).Background(theme.Faint).Children(func() {
		v.Column().Width(760).Pad(24).Radius(12).Gap(14).Background(theme.White).Border(1, theme.Border).Children(func() {
			components.Row(func() {
				components.Title("设置")
				v.Spacer()
				if components.Hand(v.Button("返回").Ghost().Disabled(u.installing)).Clicked() {
					u.settingsOpen = false
				}
			})
			v.Tabs(&u.settingsTab, []string{"updates", "gitlab", "links", "about"}, func(t string) string {
				switch t {
				case "gitlab":
					return "GitLab 集成"
				case "links":
					return "外部链接"
				case "about":
					return "关于"
				default:
					return "更新设置"
				}
			}).FillWidth()

			if u.settingsTab == "gitlab" {
				if renderGitLab != nil {
					renderGitLab()
				}
				return
			}

			if u.settingsTab == "links" {
				if renderLinks != nil {
					renderLinks()
				}
				return
			}

			if u.settingsTab == "about" {
				v.Column().FillWidth().Gap(12).PadTop(4).Children(func() {
					components.Row(func() {
						v.Row().Size(36, 36).Draw(drawAppLogo)
						v.Column().Gap(2).Children(func() {
							v.Text(buildinfo.Title).FontSize(18).Bold().Color(theme.Accent)
							components.Small(fmt.Sprintf("当前版本 %s · %s", u.version(), buildinfo.Profile))
						})
					})
					v.Wrap("RedDesk 是面向 Redmine 的轻量桌面客户端，提供多标签页工作台、分类搜索、富文本渲染与编辑、完整工单写入及 GitLab 集成能力。").FillWidth()
					v.Divider()
					components.Row(func() {
						components.Small("发布页面 · " + updater.Releases)
						v.Spacer()
						if components.Secondary("复制下载地址") {
							if v.SetClipboardText(updater.Releases) != nil {
								u.status = "无法访问剪贴板"
							} else {
								u.status = "已复制下载地址"
							}
						}
					})
				})
				return
			}

			// 更新设置
			v.Column().FillWidth().Gap(12).PadTop(4).Children(func() {
				v.Text(fmt.Sprintf("当前版本：%s", u.version())).Bold()
				if !u.supported() && !u.allowInMock {
					components.Small("开发、模拟及不支持的平台已关闭在线更新")
					return
				}
				if u.deb {
					components.Small("系统安装 · 自动下载后仍需确认，管理员授权由系统处理")
				}
				before := u.settings
				auto := !before.Manual
				v.Checkbox(&auto, "自动检测更新（启动时及每小时）")
				v.Checkbox(&u.settings.AutoDownload, "发现新版本时自动下载已签名安装包")
				u.settings.Manual = !auto
				if before != u.settings {
					u.save()
				}
				components.Row(func() {
					if components.Hand(v.Button("立即检查更新").Outline().Disabled(u.busy)).Clicked() {
						u.check(true)
					}
					if u.settings.Skip != "" {
						if components.Secondary("恢复提醒 " + u.settings.Skip) {
							u.settings.Skip = ""
							u.save()
							u.status = "已恢复版本更新提醒"
						}
					}
				})
				if u.status != "" {
					v.Wrap(u.status).FillWidth().Color(theme.Accent)
				}
				if u.hasUpdate() {
					v.Divider()
					v.Text(fmt.Sprintf("发现新版本 %s  ·  %.1f MiB", u.release.Tag, float64(u.release.Size)/(1<<20))).Bold().Color(theme.Success)
					u.changelogView(u.release.Notes)
					u.updateActions(false)
				}
				v.Divider()
				components.Row(func() {
					v.Text("自动刷新间隔").FontSize(13).Bold()
					opts := []int{0, 2, 5, 10, 15, -1}
					cur := u.settings.AutoRefreshMinutes
					v.Select(&cur, opts, func(m int) string {
						switch m {
						case -1:
							return "关闭"
						case 0:
							return "默认（5 分钟）"
						default:
							return fmt.Sprintf("%d 分钟", m)
						}
					}).Label("自动刷新间隔").Width(160)
					if cur != u.settings.AutoRefreshMinutes {
						u.settings.AutoRefreshMinutes = cur
						u.save()
						if u.onAutoRefreshChange != nil {
							u.onAutoRefreshChange(u.settings.AutoRefreshInterval())
						}
					}
				})
				components.Small("窗口回到前台、切换标签页或前台停留超过间隔时静默检测变更；后台与最小化时暂停（零请求）。")
			})
		})
	})
}
