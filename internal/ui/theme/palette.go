package theme

import (
	"time"

	"github.com/vivaui/viva/gfx"
)

var (
	Dark            bool
	Accent          = gfx.RGB(66, 84, 196)
	Faint           = gfx.RGB(246, 248, 252)
	Blue            = gfx.RGB(231, 237, 255)
	BlueHover       = gfx.RGB(214, 226, 255)
	Border          = gfx.RGB(203, 213, 225)
	Hover           = gfx.RGB(226, 233, 248)
	Press           = gfx.RGB(210, 221, 245)
	White           = gfx.RGB(255, 255, 255)
	Warn            = gfx.RGB(186, 61, 48)
	WarnBg          = gfx.RGBA(186, 61, 48, 0.14)
	WarnPanelBg     = gfx.RGB(254, 249, 195)
	WarnPanelBorder = gfx.RGB(217, 119, 6)
	WarnPanelText   = gfx.RGB(146, 64, 14)
	AccentSoft      = gfx.RGBA(66, 84, 196, 0.14)
	Success         = gfx.RGB(22, 163, 74)
	SuccessHover    = gfx.RGB(21, 128, 61)
	SuccessPress    = gfx.RGB(22, 101, 52)
	InkMuted        = gfx.RGB(71, 85, 105)
	Text            = gfx.RGB(15, 23, 42)
	ProgressTrack   = gfx.RGB(226, 232, 240)
	Shadow          = gfx.RGBA(15, 23, 42, 0.14)
	OverlayFade     = gfx.RGBA(255, 255, 255, 0.56)
	TOCBg           = gfx.RGB(255, 255, 221)
	TOCBorder       = gfx.RGB(228, 224, 184)
	TOCHover        = gfx.RGB(246, 244, 198)
	TOCPress        = gfx.RGB(238, 235, 182)
	TOCLink         = gfx.RGB(22, 114, 155)
)

// Apply 切换全局语义调色板为深色或浅色模式。
func Apply(dark bool) {
	Dark = dark
	if !dark {
		Accent = gfx.RGB(66, 84, 196)
		Faint = gfx.RGB(246, 248, 252)
		Blue = gfx.RGB(231, 237, 255)
		BlueHover = gfx.RGB(214, 226, 255)
		Border = gfx.RGB(203, 213, 225)
		Hover = gfx.RGB(226, 233, 248)
		Press = gfx.RGB(210, 221, 245)
		White = gfx.RGB(255, 255, 255)
		Warn = gfx.RGB(186, 61, 48)
		WarnBg = gfx.RGBA(186, 61, 48, 0.14)
		WarnPanelBg = gfx.RGB(254, 249, 195)
		WarnPanelBorder = gfx.RGB(217, 119, 6)
		WarnPanelText = gfx.RGB(146, 64, 14)
		AccentSoft = gfx.RGBA(66, 84, 196, 0.14)
		Success = gfx.RGB(22, 163, 74)
		SuccessHover = gfx.RGB(21, 128, 61)
		SuccessPress = gfx.RGB(22, 101, 52)
		InkMuted = gfx.RGB(71, 85, 105)
		Text = gfx.RGB(15, 23, 42)
		ProgressTrack = gfx.RGB(226, 232, 240)
		Shadow = gfx.RGBA(15, 23, 42, 0.14)
		OverlayFade = gfx.RGBA(255, 255, 255, 0.56)
		TOCBg = gfx.RGB(255, 255, 221)
		TOCBorder = gfx.RGB(228, 224, 184)
		TOCHover = gfx.RGB(246, 244, 198)
		TOCPress = gfx.RGB(238, 235, 182)
		TOCLink = gfx.RGB(22, 114, 155)
		return
	}
	Accent = gfx.RGB(129, 148, 248)
	Faint = gfx.RGB(28, 33, 43)
	Blue = gfx.RGB(38, 52, 86)
	BlueHover = gfx.RGB(48, 66, 108)
	Border = gfx.RGB(56, 65, 82)
	Hover = gfx.RGB(48, 57, 74)
	Press = gfx.RGB(60, 71, 92)
	White = gfx.RGB(19, 23, 30)
	Warn = gfx.RGB(248, 113, 113)
	WarnBg = gfx.RGBA(248, 113, 113, 0.18)
	WarnPanelBg = gfx.RGB(56, 42, 18)
	WarnPanelBorder = gfx.RGB(217, 119, 6)
	WarnPanelText = gfx.RGB(253, 224, 71)
	AccentSoft = gfx.RGBA(129, 148, 248, 0.20)
	Success = gfx.RGB(74, 222, 128)
	SuccessHover = gfx.RGB(34, 197, 94)
	SuccessPress = gfx.RGB(22, 163, 74)
	InkMuted = gfx.RGB(160, 174, 192)
	Text = gfx.RGB(229, 235, 245)
	ProgressTrack = gfx.RGB(48, 56, 70)
	Shadow = gfx.RGBA(0, 0, 0, 0.42)
	OverlayFade = gfx.RGBA(19, 23, 30, 0.58)
	TOCBg = gfx.RGB(44, 42, 30)
	TOCBorder = gfx.RGB(84, 78, 52)
	TOCHover = gfx.RGB(58, 55, 38)
	TOCPress = gfx.RGB(72, 68, 48)
	TOCLink = gfx.RGB(147, 197, 253)
}

// GfxTheme 返回与当前深浅色一致的 Viva 基础主题。
func GfxTheme() gfx.Theme {
	var t gfx.Theme
	if Dark {
		t = gfx.DarkTheme()
	} else {
		t = gfx.LightTheme()
	}
	// 关闭默认 150ms 状态过渡动画保证悬停即时变色；Tooltip 保留 350ms 驻留延迟避免滑过按钮即刻重建文本层
	t.Transition = gfx.Motion{}
	t.TooltipDelay = 350 * time.Millisecond
	return t
}
