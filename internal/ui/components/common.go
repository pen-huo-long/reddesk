package components

import (
	"github.com/vivaui/viva/base"
	vivacomp "github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	vivastyle "github.com/vivaui/viva/style"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/theme"
)

// TransparentSlot 是一个视觉完全透明（8-bit 混合结果为 0）但 Alpha > 0 的占位背景色，
// 用于在 Viva 渲染管线中稳定占住 1 个背景矩形槽位，避免 Hover 时插删矩形引起整屏级联脏区与文字重传。
var TransparentSlot = gfx.Color{Alpha: 0.001}

func ghostButtonRecipe(palette gfx.Theme, variant vivastyle.ButtonVariant, state gfx.State) vivastyle.ButtonLook {
	look := vivacomp.ButtonRecipe(palette, variant, state)
	if !look.Filled {
		look.Filled = true
		look.Background = TransparentSlot
	}
	return look
}

func Row(body func()) { v.Row().FillWidth().Items(v.Center).Gap(9).Children(body) }

func Small(s string) { v.Text(s).FontSize(13).Muted().Ellipsis() }

func Title(s string) { v.Text(s).FontSize(17).Bold() }

func Hand(b v.Box) v.Box {
	n := b.N()
	if n.ID.IsZero() {
		return b
	}
	if n.Kind == base.KindButton && n.Variant == vivastyle.VariantGhost && !n.Outline {
		b = b.ButtonRecipe(ghostButtonRecipe)
	}
	// Linux 后端切换光标会触发同步 XCB 往返加载/释放，已有悬停视觉反馈的按钮统一保持默认光标
	return b.HitWith(n.ID, n.Label, gfx.HitOptions{Role: gfx.RoleButton})
}

func Hoverable(b v.Box, hoverBg, pressBg gfx.Color) v.Box {
	if b.N().Background.Alpha <= 0 {
		b = b.Background(TransparentSlot)
	}
	return Hand(b).
		Hover(v.Look{}.Background(hoverBg)).
		Pressed(v.Look{}.Background(pressBg))
}

func HoverCard(b v.Box) v.Box {
	if b.N().Background.Alpha <= 0 {
		b = b.Background(TransparentSlot)
	}
	return Hand(b).
		Border(1, TransparentSlot).
		Hover(v.Look{}.Background(theme.Blue).Border(theme.Accent)).
		Pressed(v.Look{}.Background(theme.BlueHover).Border(theme.Accent))
}

// IconButtonSpec 描述统一的轻量图标按钮（借鉴 motty declareIconButtonWithOptions）：
// 直接在 ButtonBase 内挂载单个 v.Icon 并固定背景槽位，避免多余嵌套与 Hover 重建。
type IconButtonSpec struct {
	Label     string
	Icon      gfx.Icon
	Size      float32
	Width     float32
	Height    float32
	IconSize  float32
	Radius    float32
	Bg        gfx.Color
	HoverBg   gfx.Color
	PressBg   gfx.Color
	Ink       gfx.Color
	HoverInk  gfx.Color
	Tooltip   string
	Disabled  bool
	SkipFocus bool
}

func IconButton(spec IconButtonSpec) v.Box {
	w, h := spec.Size, spec.Size
	if w <= 0 {
		w = 28
	}
	if h <= 0 {
		h = 28
	}
	if spec.Width > 0 {
		w = spec.Width
	}
	if spec.Height > 0 {
		h = spec.Height
	}
	iconSize := spec.IconSize
	if iconSize <= 0 {
		iconSize = 16
	}
	radius := spec.Radius
	if radius <= 0 {
		radius = 6
	}
	bg := spec.Bg
	if bg.Alpha <= 0 {
		bg = TransparentSlot
	}
	hoverBg := spec.HoverBg
	if hoverBg.Alpha <= 0 {
		hoverBg = theme.Hover
	}
	pressBg := spec.PressBg
	if pressBg.Alpha <= 0 {
		pressBg = theme.Press
	}
	ink := spec.Ink
	if ink.Alpha <= 0 {
		ink = theme.InkMuted
	}

	btn := v.ButtonBase(spec.Label).Size(w, h).Radius(radius).Background(bg).Disabled(spec.Disabled)
	if !spec.Disabled {
		btn = btn.Hover(v.Look{}.Background(hoverBg)).Pressed(v.Look{}.Background(pressBg))
	}
	if n := btn.N(); !n.ID.IsZero() {
		btn = btn.HitWith(n.ID, n.Label, gfx.HitOptions{
			Role:      gfx.RoleButton,
			SkipFocus: spec.SkipFocus,
		})
	}
	if spec.Tooltip != "" {
		btn = btn.Tooltip(spec.Tooltip)
	}
	btn = btn.Children(func() {
		glyph := v.Icon(spec.Icon).Size(iconSize, iconSize).Color(ink)
		if !spec.Disabled {
			hoverInk := spec.HoverInk
			if hoverInk.Alpha <= 0 {
				hoverInk = theme.Text
			}
			glyph.StateFrom(btn).
				Hover(v.Look{}.Color(hoverInk)).
				Pressed(v.Look{}.Color(hoverInk))
		}
	})
	return btn
}

func LabelButton(text, hitLabel string) v.Box {
	if hitLabel == "" || hitLabel == text {
		return v.Button(text)
	}
	return v.Button(hitLabel).Children(func() {
		v.Text(text)
	})
}

func Secondary(s string) bool { return SecondaryBox(s).Clicked() }

func SecondaryBox(s string) v.Box {
	return Hand(v.Button(s).Outline()).
		Hover(v.Look{}.Background(theme.Hover).Border(theme.Accent)).
		Pressed(v.Look{}.Background(theme.Press).Border(theme.Accent))
}
