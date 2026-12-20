package components

import (
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/theme"
)

func Row(body func()) { v.Row().FillWidth().Items(v.Center).Gap(9).Children(body) }

func Small(s string) { v.Text(s).FontSize(13).Muted().Ellipsis() }

func Title(s string) { v.Text(s).FontSize(17).Bold() }

func Hand(b v.Box) v.Box {
	n := b.N()
	if n.ID.IsZero() {
		return b
	}
	return b.HitWith(n.ID, n.Label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand})
}

func Hoverable(b v.Box, hoverBg, pressBg gfx.Color) v.Box {
	return Hand(b).
		Hover(v.Look{}.Background(hoverBg)).
		Pressed(v.Look{}.Background(pressBg)).
		Transition()
}

func HoverCard(b v.Box) v.Box {
	return Hand(b).
		Border(1, gfx.Color{}).
		Hover(v.Look{}.Background(theme.Blue).Border(theme.Accent)).
		Pressed(v.Look{}.Background(theme.BlueHover).Border(theme.Accent)).
		Transition()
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

func SecondaryBox(s string) v.Box { return Hand(v.Button(s).Outline()) }
