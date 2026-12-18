// Package ui adapts the RedDesk workbench to the Viva desktop.
package ui

import (
	"context"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"reddesk/internal/buildinfo"
	r "reddesk/internal/redmine"
	"reddesk/internal/store"
	"reddesk/internal/workbench"
)

type filterOpens struct {
	project, status, tracker, priority, version, category, assignee, author bool
}

type model struct {
	*workbench.Model
	read                        reading
	raw, userMenu, showActivity bool
	updates                     *updates
	restore, auto, focus        bool
	editing, deleting           int
	presetName, panel, tab      string
	notes, filterSearch         string
	filterOpens                 filterOpens
	listVersion                 uint64
	split                       v.SplitterState
	list                        v.ListState
	selection                   v.TextSelectionState
	headerSelection             v.TextSelectionState
}

func Run(base, key string, fixture *r.Client) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var canvas gfx.Canvas
	return app.RunCanvas(config(ctx, base, key, fixture), &canvas)
}

func config(ctx context.Context, base, key string, fixture *r.Client) app.Config {
	delivery := &app.Delivery{}
	m := &model{Model: workbench.New(ctx, delivery.Post, base, key, fixture), auto: key != "" || fixture != nil}
	if base == "" && key == "" && fixture == nil {
		m.restore = true
	}
	m.updates = &updates{ctx: ctx, post: delivery.Post}
	m.split.Pos = 370
	theme := gfx.LightTheme()
	page := v.NewPage(v.PageConfig{View: m.page, Theme: &theme})
	return desktop.Configure(page, app.Config{Title: buildinfo.Title, Width: 1280, Height: 850, MinWidth: 960, MinHeight: 640, Delivery: delivery})
}

func (m *model) save(items []store.Preset) {
	if m.Save(items) {
		m.presetName = ""
		m.editing, m.deleting = 0, 0
	}
}
