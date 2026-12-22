package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

type datePickerState struct {
	open  bool
	year  int
	month time.Month
}

func (m *model) datePickerState(id string) *datePickerState {
	if m.datePickers == nil {
		m.datePickers = make(map[string]*datePickerState)
	}
	st := m.datePickers[id]
	if st == nil {
		if len(m.datePickers) >= 64 {
			for k, existing := range m.datePickers {
				if existing == nil || !existing.open {
					delete(m.datePickers, k)
				}
			}
		}
		now := time.Now()
		st = &datePickerState{year: now.Year(), month: now.Month()}
		m.datePickers[id] = st
	}
	return st
}

func parseDateValue(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if len(s) >= 10 {
		s = s[:10]
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (m *model) shiftDatePickerMonth(st *datePickerState, delta int) {
	t := time.Date(st.year, st.month, 1, 0, 0, 0, 0, time.Local).AddDate(0, delta, 0)
	st.year = t.Year()
	st.month = t.Month()
}

func (m *model) datePicker(id, hitLabel string, val *string, placeholder string, allowClear, disabled bool) {
	st := m.datePickerState(id)
	curVal := strings.TrimSpace(*val)
	display := curVal
	isEmpty := display == ""
	if isEmpty {
		display = placeholder
		if display == "" {
			display = "选择日期"
		}
	}

	trigger := components.Hoverable(
		v.ButtonBase(hitLabel).FillWidth().Background(theme.White).Border(1, theme.Border).Radius(6).PadX(10).PadY(6).Disabled(disabled),
		theme.Hover, theme.Press,
	).Children(func() {
		v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
			txt := v.Text(display).Ellipsis().Basis(0).Grow(1)
			if isEmpty {
				txt.Muted()
			}
			v.Text("▾").Muted().Shrink(0)
		})
	})

	if trigger.Clicked() {
		wasOpen := st.open
		for k, other := range m.datePickers {
			if k != id {
				other.open = false
			}
		}
		if !wasOpen {
			if parsed, ok := parseDateValue(curVal); ok {
				st.year = parsed.Year()
				st.month = parsed.Month()
			} else {
				now := time.Now()
				st.year = now.Year()
				st.month = now.Month()
			}
		}
		st.open = !wasOpen
	}

	v.Popover(trigger, &st.open, v.PopoverSpec{Align: v.Start, Instant: true}, func() {
		now := time.Now()
		todayStr := now.Format("2006-01-02")
		selectedDate, hasSelected := parseDateValue(curVal)
		selectedStr := ""
		if hasSelected {
			selectedStr = selectedDate.Format("2006-01-02")
		}

		v.Column().Width(266).Background(theme.White).Border(1, theme.Border).Radius(8).Pad(10).Gap(6).Children(func() {
			// 顶部年月导航
			v.Row().FillWidth().Items(v.Center).Gap(4).Children(func() {
				if components.Hand(components.LabelButton("«", "上一年 "+id).Ghost().Height(26).PadX(6)).Clicked() {
					st.year--
				}
				if components.Hand(components.LabelButton("‹", "上一月 "+id).Ghost().Height(26).PadX(6)).Clicked() {
					m.shiftDatePickerMonth(st, -1)
				}
				v.Row().Basis(0).Grow(1).Items(v.Center).Justify(v.Center).Children(func() {
					v.Text(fmt.Sprintf("%d年 %02d月", st.year, int(st.month))).Bold().FontSize(13)
				})
				if components.Hand(components.LabelButton("›", "下一月 "+id).Ghost().Height(26).PadX(6)).Clicked() {
					m.shiftDatePickerMonth(st, 1)
				}
				if components.Hand(components.LabelButton("»", "下一年 "+id).Ghost().Height(26).PadX(6)).Clicked() {
					st.year++
				}
			})

			// 星期表头（周一为首列）
			v.Row().FillWidth().Gap(2).Children(func() {
				for _, wd := range []string{"一", "二", "三", "四", "五", "六", "日"} {
					v.Row().Basis(0).Grow(1).Height(24).Items(v.Center).Justify(v.Center).Children(func() {
						v.Text(wd).FontSize(12).Muted()
					})
				}
			})

			// 当月日期网格（最多 6 行 × 7 列）
			first := time.Date(st.year, st.month, 1, 0, 0, 0, 0, time.Local)
			offset := (int(first.Weekday()) + 6) % 7
			daysInMonth := time.Date(st.year, st.month+1, 0, 0, 0, 0, 0, time.Local).Day()
			totalCells := offset + daysInMonth
			rows := (totalCells + 6) / 7
			for row := range rows {
				v.Row().FillWidth().Gap(2).Children(func() {
					for col := range 7 {
						cell := row*7 + col
						day := cell - offset + 1
						if day < 1 || day > daysInMonth {
							v.Row().Basis(0).Grow(1).Height(28)
							continue
						}
						dateStr := fmt.Sprintf("%04d-%02d-%02d", st.year, int(st.month), day)
						isSelected := dateStr == selectedStr
						isToday := dateStr == todayStr
						btn := components.LabelButton(strconv.Itoa(day), "选择日期 "+id+" "+dateStr).Basis(0).Grow(1).Height(28).PadX(0)
						switch {
						case isSelected:
							btn = btn.Primary()
						case isToday:
							btn = btn.Outline()
						default:
							btn = btn.Ghost()
						}
						if components.Hand(btn).Clicked() {
							*val = dateStr
							st.open = false
						}
					}
				})
			}

			v.Divider()
			v.Row().FillWidth().Items(v.Center).Gap(6).Children(func() {
				if components.Hand(components.LabelButton("今天", "今天 "+id).Outline().Height(26).PadX(10)).Clicked() {
					*val = todayStr
					st.year = now.Year()
					st.month = now.Month()
					st.open = false
				}
				v.Spacer()
				if allowClear {
					if components.Hand(components.LabelButton("清空", "清空日期 "+id).Ghost().Height(26).PadX(10).Disabled(curVal == "")).Clicked() {
						*val = ""
						st.open = false
					}
				}
			})
		})
	})
}
