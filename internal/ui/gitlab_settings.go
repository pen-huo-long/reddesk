package ui

import (
	"fmt"
	"strings"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/gitlab"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

func (m *model) syncGitLabEditBuffer() {
	if m.glEditLoaded {
		return
	}
	cfg := m.GitLabConfig
	m.glEditURL = cfg.URL
	m.glEditDefaultProj = cfg.DefaultProject
	var lines []string
	for _, a := range cfg.ProjectAliases {
		if strings.TrimSpace(a.Name) != "" && strings.TrimSpace(a.Project) != "" {
			lines = append(lines, a.Name+"="+a.Project)
		}
	}
	m.glEditAliasesText = strings.Join(lines, "\n")
	m.glEditPrefixes = strings.Join(cfg.NormalizedPrefixes(), ",")
	m.glEditCustomMRURL = cfg.CustomMRURL
	m.glEditCustomTestURL = cfg.CustomTestURL
	m.glEditCustomPipePref = cfg.CustomTestPipelinePrefix
	m.glEditCustomBranchVar = cfg.BranchVar()
	m.glEditCustomProjFilt = cfg.CustomTestProjectFilter
	m.glEditToken = ""
	m.glEditTokenDirty = false
	m.glEditMsg = ""
	m.glEditErr = ""
	m.glEditLoaded = true
}

func (m *model) parseGitLabEditConfig() (gitlab.Config, error) {
	var aliases []gitlab.ProjectAlias
	for _, line := range strings.Split(m.glEditAliasesText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, proj, ok := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		proj = strings.TrimSpace(proj)
		if !ok || name == "" || proj == "" {
			return gitlab.Config{}, fmt.Errorf("项目别名格式应为「别名=项目ID或路径」：%s", line)
		}
		aliases = append(aliases, gitlab.ProjectAlias{Name: name, Project: proj})
	}
	var prefixes []string
	for _, p := range strings.Split(strings.ReplaceAll(m.glEditPrefixes, "，", ","), ",") {
		if t := strings.TrimSpace(p); t != "" {
			prefixes = append(prefixes, t)
		}
	}
	cfg := gitlab.Config{
		URL:                      strings.TrimSpace(m.glEditURL),
		DefaultProject:           strings.TrimSpace(m.glEditDefaultProj),
		ProjectAliases:           aliases,
		BranchPrefixes:           prefixes,
		CustomMRURL:              strings.TrimSpace(m.glEditCustomMRURL),
		CustomTestURL:            strings.TrimSpace(m.glEditCustomTestURL),
		CustomTestPipelinePrefix: strings.TrimSpace(m.glEditCustomPipePref),
		CustomTestBranchVar:      strings.TrimSpace(m.glEditCustomBranchVar),
		CustomTestProjectFilter:  strings.TrimSpace(m.glEditCustomProjFilt),
	}
	return cfg, nil
}

func (m *model) gitlabSettingsView() {
	m.syncGitLabEditBuffer()
	v.Scroll().MaxHeight(470).FillWidth().AlwaysScrollbars().PadRight(8).Children(func() {
		v.Column().FillWidth().Gap(12).PadTop(4).Children(func() {
			if !m.Connected() {
				components.Small("提示：连接 Redmine 后，GitLab 配置将按当前账号隔离保存。")
			}
			v.Column().FillWidth().Gap(4).Children(func() {
				v.Text("GitLab 实例地址").FontSize(13).Bold()
				v.Key("gl-url")
				v.TextField(&m.glEditURL, "GitLab 实例地址", "https://gitlab.example.org").FillWidth()
			})

			v.Column().FillWidth().Gap(4).Children(func() {
				components.Row(func() {
					v.Text("个人访问令牌（PAT，建议 read_api / api）").FontSize(13).Bold()
					v.Spacer()
					if m.GitLabTokenSaved && !m.glEditTokenDirty {
						v.Text("已保存在系统密钥环").FontSize(12).Color(theme.Success)
					}
					if strings.HasPrefix(strings.TrimSpace(m.glEditURL), "https://") {
						if components.Hand(components.LabelButton("创建令牌", "打开 GitLab 创建令牌页面").Ghost().Height(24).PadX(6)).Clicked() {
							target := strings.TrimRight(strings.TrimSpace(m.glEditURL), "/") + "/-/user_settings/personal_access_tokens/legacy/new"
							m.openExternal(target)
						}
					}
				})
				components.Row(func() {
					before := m.glEditToken
					placeholder := "留空保留当前令牌或匿名访问"
					if !m.GitLabTokenSaved {
						placeholder = "输入 Personal Access Token（仅存系统密钥环）"
					}
					v.Key("gl-token")
					v.TextField(&m.glEditToken, "GitLab 令牌", placeholder).Secure().Basis(0).Grow(1)
					if m.glEditToken != before {
						m.glEditTokenDirty = true
					}
					if m.GitLabTokenSaved || m.glEditToken != "" {
						if components.Secondary("清除令牌") {
							m.ClearGitLabToken()
							m.glEditToken = ""
							m.glEditTokenDirty = false
							m.glEditMsg = "已清除 GitLab 令牌"
							m.glEditErr = ""
						}
					}
				})
			})

			v.Column().FillWidth().Gap(4).Children(func() {
				v.Text("默认项目").FontSize(13).Bold()
				v.Key("gl-default-proj")
				v.TextField(&m.glEditDefaultProj, "GitLab 默认项目", "项目名、路径或 ID（如 demo-core、group/repo 或 7）").FillWidth()
				components.Small("支持直接填项目名自动识别；跨仓分支（如 repo:feature/xxx）也会自动匹配。")
			})

			advLabel := "▸ 高级设置（分支规则、项目映射与自定义接口，可选）"
			if m.glEditAdvancedOpen {
				advLabel = "▾ 高级设置（分支规则、项目映射与自定义接口，可选）"
			}
			if components.Hand(components.LabelButton(advLabel, "切换 GitLab 高级设置").Ghost().Height(28).PadX(4)).Clicked() {
				m.glEditAdvancedOpen = !m.glEditAdvancedOpen
			}

			if m.glEditAdvancedOpen {
				v.Column().FillWidth().Background(theme.Faint).Radius(8).Pad(12).Gap(10).Children(func() {
					v.Column().FillWidth().Gap(4).Children(func() {
						v.Text("分支前缀（逗号分隔）").FontSize(12).Bold()
						v.Key("gl-prefixes")
						v.TextField(&m.glEditPrefixes, "分支前缀", "hotfix,feature").FillWidth()
					})
					v.Column().FillWidth().Gap(4).Children(func() {
						v.Text("项目别名映射（可选，每行一条：别名=项目ID或路径）").FontSize(12).Bold()
						v.Key("gl-aliases")
						v.TextArea(&m.glEditAliasesText, "项目别名映射", "demo-core=7\ndemo-web=group/demo-web").FillWidth().Height(74)
						components.Small("一般无需填写；仅当跨仓别名无法通过项目名自动匹配或存在同名仓库时使用。")
					})
					v.Divider()
					components.Small("以下自定义接口仅在需要对接额外聚合 MR / 自动化测试服务时填写；自定义测试接口为只读 GET 且不发送任何凭据。")
					v.Column().FillWidth().Gap(4).Children(func() {
						v.Text("自定义 MR 查询接口（HTTPS，可选）").FontSize(12).Bold()
						v.Key("gl-custom-mr")
						v.TextField(&m.glEditCustomMRURL, "自定义 MR 接口", "https://gitlab.example.org/api_merge_requests").FillWidth()
					})
					v.Column().FillWidth().Gap(4).Children(func() {
						v.Text("自定义测试任务接口（HTTP/HTTPS，可选）").FontSize(12).Bold()
						v.Key("gl-custom-test")
						v.TextField(&m.glEditCustomTestURL, "自定义测试接口", "https://ci.example.org/api_autotest_jobs").FillWidth()
					})
					v.Column().FillWidth().Gap(4).Children(func() {
						v.Text("测试流水线跳转前缀（HTTPS，可选）").FontSize(12).Bold()
						v.Key("gl-custom-pipe")
						v.TextField(&m.glEditCustomPipePref, "测试流水线前缀", "https://gitlab.example.org/group/autotest/-/pipelines/").FillWidth()
					})
					v.Row().FillWidth().Gap(10).Children(func() {
						v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
							v.Text("测试分支变量名").FontSize(12).Bold()
							v.Key("gl-custom-var")
							v.TextField(&m.glEditCustomBranchVar, "测试分支变量名", "如 BRANCH").FillWidth()
						})
						v.Column().Basis(0).Grow(1).Gap(4).Children(func() {
							v.Text("测试项目过滤别名（可选）").FontSize(12).Bold()
							v.Key("gl-custom-filter")
							v.TextField(&m.glEditCustomProjFilt, "测试项目过滤别名", "留空表示不过滤").FillWidth()
						})
					})
				})
			}

			if m.glEditErr != "" {
				v.Wrap(m.glEditErr).FillWidth().Color(theme.Warn).FontSize(12)
			}
			if m.GitLabTestErr != "" {
				v.Wrap(m.GitLabTestErr).FillWidth().Color(theme.Warn).FontSize(12)
			}
			if m.glEditMsg != "" {
				v.Wrap(m.glEditMsg).FillWidth().Color(theme.Success).FontSize(12)
			}
			if m.GitLabTestMsg != "" {
				v.Wrap(m.GitLabTestMsg).FillWidth().Color(theme.Success).FontSize(12)
			}

			components.Row(func() {
				testLabel := "测试连接"
				if m.GitLabTestBusy {
					testLabel = "正在测试…"
				}
				if components.Hand(v.Button(testLabel).Outline().Disabled(m.GitLabTestBusy)).Clicked() {
					m.glEditErr = ""
					m.glEditMsg = ""
					cfg, err := m.parseGitLabEditConfig()
					if err != nil {
						m.glEditErr = err.Error()
					} else {
						useSaved := !m.glEditTokenDirty && strings.TrimSpace(m.glEditToken) == ""
						m.TestGitLabConnection(cfg, m.glEditToken, useSaved)
					}
				}
				v.Spacer()
				if components.Hand(components.LabelButton("重置", "重置 GitLab 设置表单").Ghost()).Clicked() {
					m.glEditLoaded = false
					m.syncGitLabEditBuffer()
				}
				if components.Hand(v.Button("保存配置")).Clicked() {
					m.glEditErr = ""
					m.glEditMsg = ""
					m.GitLabTestErr = ""
					m.GitLabTestMsg = ""
					cfg, err := m.parseGitLabEditConfig()
					if err != nil {
						m.glEditErr = err.Error()
					} else if err := m.SaveGitLabConfig(cfg, m.glEditToken, m.glEditTokenDirty); err != nil {
						m.glEditErr = err.Error()
					} else {
						m.glEditToken = ""
						m.glEditTokenDirty = false
						m.glEditMsg = "GitLab 配置已保存"
					}
				}
			})
		})
	})
}
