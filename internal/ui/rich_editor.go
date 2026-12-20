package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	v "github.com/vivaui/viva/ui"

	r "reddesk/internal/redmine"
	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

type richEditorConfig struct {
	ID           string
	FieldLabel   string
	Placeholder  string
	Text         *string
	Mode         *string // "edit", "preview", "split"
	Height       float32
	State        *tabViewState
	Ctx          richContext
	Attachments  []r.Attachment
	OnPasteFiles func([]string)
	OnPasteImage func(filename string, data []byte)
}

func isImageExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func appendTextileSnippet(dst *string, snippet string) {
	if strings.TrimSpace(*dst) == "" {
		*dst = snippet
		return
	}
	if strings.HasSuffix(*dst, "\n") {
		*dst += snippet
	} else {
		*dst += "\n" + snippet
	}
}

func (m *model) richEditor(cfg richEditorConfig) {
	if *cfg.Mode != "preview" && *cfg.Mode != "split" {
		*cfg.Mode = "edit"
	}
	h := cfg.Height
	if h <= 0 {
		h = 120
	}

	v.Column().FillWidth().Border(1, theme.Border).Radius(7).Background(theme.White).Gap(0).Children(func() {
		// 工具栏：编辑 / 预览 / 编辑+预览 + 常用 Textile 按钮（流式折行防溢出）
		v.Flow().FillWidth().Background(theme.Faint).PadX(8).PadY(5).Gap(4).Children(func() {
			for _, tab := range []struct {
				mode, text, label string
			}{
				{"edit", "编辑", "编辑模式 " + cfg.ID},
				{"preview", "预览", "预览模式 " + cfg.ID},
				{"split", "编辑+预览", "分栏模式 " + cfg.ID},
			} {
				b := components.LabelButton(tab.text, tab.label).Height(26).PadX(8)
				if *cfg.Mode == tab.mode {
					b = b.Primary()
				} else {
					b = b.Outline()
				}
				if components.Hand(b).Clicked() {
					*cfg.Mode = tab.mode
				}
			}

			v.Row().Width(6).Shrink(0)
			for _, tool := range []struct {
				key, tip, snippet string
			}{
				{"B", "粗体", "*粗体*"},
				{"I", "斜体", "_斜体_"},
				{"U", "下划线", "+下划线+"},
				{"S", "删除线", "-删除线-"},
				{"C", "行内代码", "@code@"},
				{"H1", "一级标题", "h1. 标题"},
				{"H2", "二级标题", "h2. 标题"},
				{"H3", "三级标题", "h3. 标题"},
				{"•", "无序列表", "* 列表项"},
				{"1.", "有序列表", "# 列表项"},
				{"”", "引用", "bq. 引用内容"},
				{"表", "表格", "|_. 列1 |_. 列2 |\n| 值1 | 值2 |"},
				{"pre", "代码块", "<pre><code class=\"text\">\n代码\n</code></pre>"},
				{"图", "图片", "!image.png!"},
			} {
				btn := components.LabelButton(tool.key, "工具 "+tool.key+" "+cfg.ID).Outline().Height(26).PadX(8).Tooltip(tool.tip)
				if components.Hand(btn).Clicked() {
					if *cfg.Mode == "preview" {
						*cfg.Mode = "edit"
					}
					appendTextileSnippet(cfg.Text, tool.snippet)
				}
			}
		})
		v.Divider()

		onPaste := func(string) bool {
			if cfg.OnPasteFiles != nil {
				if paths, err := app.ClipboardFiles(); err == nil && len(paths) > 0 {
					cfg.OnPasteFiles(paths)
					for _, p := range paths {
						name := filepath.Base(p)
						if isImageExt(name) {
							appendTextileSnippet(cfg.Text, "!"+name+"!")
						} else {
							appendTextileSnippet(cfg.Text, "attachment:"+name)
						}
					}
					return true
				}
			}
			if cfg.OnPasteImage != nil && app.HasClipboardImage() {
				if data, err := app.ClipboardImagePNG(); err == nil && len(data) > 0 {
					m.pasteSeq++
					name := fmt.Sprintf("clipboard-%s-%d.png", time.Now().Format("20060102150405"), m.pasteSeq)
					cfg.OnPasteImage(name, data)
					appendTextileSnippet(cfg.Text, "!"+name+"!")
					return true
				}
			}
			return false
		}

		renderPreview := func(fill bool) {
			box := v.Column().Background(theme.White).Pad(10)
			if fill {
				box = box.FillWidth().MinHeight(h)
			} else {
				box = box.Basis(0).Grow(1).MinHeight(h)
			}
			box.Children(func() {
				if strings.TrimSpace(*cfg.Text) == "" {
					components.Small("无预览")
					return
				}
				m.rich(cfg.State, "编辑器预览-"+cfg.ID, *cfg.Text, cfg.Ctx, cfg.Attachments)
			})
		}

		switch *cfg.Mode {
		case "preview":
			renderPreview(true)
		case "split":
			v.Row().FillWidth().Gap(0).Children(func() {
				v.Column().Basis(0).Grow(1).Children(func() {
					v.TextArea(cfg.Text, cfg.FieldLabel, cfg.Placeholder).FillWidth().Height(h).OnPaste(onPaste)
				})
				v.Row().Width(1).Shrink(0).Background(theme.Border)
				renderPreview(false)
			})
		default:
			v.TextArea(cfg.Text, cfg.FieldLabel, cfg.Placeholder).FillWidth().Height(h).OnPaste(onPaste)
		}
	})
}
