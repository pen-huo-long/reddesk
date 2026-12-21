package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	v "github.com/vivaui/viva/ui"

	"reddesk/internal/ui/components"
	"reddesk/internal/ui/theme"
)

type tableModalState struct {
	open      bool
	editorID  string
	target    *string
	syncSt    *editorSyncState
	caret     int
	hasHeader bool
	cells     [][]string
	selRow    int
	selCol    int
	undoStack [][][]string
	redoStack [][][]string
}

func cloneTableCells(src [][]string) [][]string {
	dst := make([][]string, len(src))
	for i := range src {
		row := make([]string, len(src[i]))
		copy(row, src[i])
		dst[i] = row
	}
	return dst
}

func defaultTableCells() [][]string {
	return [][]string{
		{"标题1", "标题2", "标题3", "标题4"},
		{"", "", "", ""},
		{"", "", "", ""},
		{"", "", "", ""},
	}
}

func (m *model) openTableModal(editorID string, target *string, st *editorSyncState) {
	src := ""
	if target != nil {
		src = *target
	}
	caret := utf8.RuneCountInString(src)
	if st != nil {
		if ed := st.field.GetEditor(); ed != nil {
			caret = ed.Selection().End
		}
	}
	m.tableModal = tableModalState{
		open:      true,
		editorID:  editorID,
		target:    target,
		syncSt:    st,
		caret:     caret,
		hasHeader: true,
		cells:     defaultTableCells(),
		selRow:    1,
		selCol:    0,
	}
}

func (t *tableModalState) pushUndo() {
	if len(t.cells) == 0 {
		return
	}
	t.undoStack = append(t.undoStack, cloneTableCells(t.cells))
	if len(t.undoStack) > 40 {
		t.undoStack = t.undoStack[1:]
	}
	t.redoStack = nil
}

func (t *tableModalState) colCount() int {
	cols := 0
	for _, r := range t.cells {
		if len(r) > cols {
			cols = len(r)
		}
	}
	return cols
}

func (t *tableModalState) ensureValidSelection() {
	if len(t.cells) == 0 {
		t.cells = [][]string{{""}}
	}
	if t.selRow < 0 {
		t.selRow = 0
	}
	if t.selRow >= len(t.cells) {
		t.selRow = len(t.cells) - 1
	}
	cols := max(1, t.colCount())
	for i := range t.cells {
		for len(t.cells[i]) < cols {
			t.cells[i] = append(t.cells[i], "")
		}
	}
	if t.selCol < 0 {
		t.selCol = 0
	}
	if t.selCol >= cols {
		t.selCol = cols - 1
	}
}

func (t *tableModalState) insertRowAbove() {
	t.ensureValidSelection()
	t.pushUndo()
	row := make([]string, t.colCount())
	idx := t.selRow
	t.cells = append(t.cells[:idx], append([][]string{row}, t.cells[idx:]...)...)
	t.ensureValidSelection()
}

func (t *tableModalState) insertRowBelow() {
	t.ensureValidSelection()
	t.pushUndo()
	row := make([]string, t.colCount())
	idx := t.selRow + 1
	t.cells = append(t.cells[:idx], append([][]string{row}, t.cells[idx:]...)...)
	t.selRow = idx
	t.ensureValidSelection()
}

func (t *tableModalState) insertColLeft() {
	t.ensureValidSelection()
	t.pushUndo()
	idx := t.selCol
	for i := range t.cells {
		row := t.cells[i]
		t.cells[i] = append(row[:idx], append([]string{""}, row[idx:]...)...)
	}
	t.ensureValidSelection()
}

func (t *tableModalState) insertColRight() {
	t.ensureValidSelection()
	t.pushUndo()
	idx := t.selCol + 1
	for i := range t.cells {
		row := t.cells[i]
		t.cells[i] = append(row[:idx], append([]string{""}, row[idx:]...)...)
	}
	t.selCol = idx
	t.ensureValidSelection()
}

func (t *tableModalState) removeRow() {
	t.ensureValidSelection()
	if len(t.cells) <= 1 {
		return
	}
	t.pushUndo()
	idx := t.selRow
	t.cells = append(t.cells[:idx], t.cells[idx+1:]...)
	t.ensureValidSelection()
}

func (t *tableModalState) removeCol() {
	t.ensureValidSelection()
	if t.colCount() <= 1 {
		return
	}
	t.pushUndo()
	idx := t.selCol
	for i := range t.cells {
		if idx < len(t.cells[i]) {
			t.cells[i] = append(t.cells[i][:idx], t.cells[i][idx+1:]...)
		}
	}
	t.ensureValidSelection()
}

func (t *tableModalState) undo() {
	if len(t.undoStack) == 0 {
		return
	}
	t.redoStack = append(t.redoStack, cloneTableCells(t.cells))
	last := t.undoStack[len(t.undoStack)-1]
	t.undoStack = t.undoStack[:len(t.undoStack)-1]
	t.cells = last
	t.ensureValidSelection()
}

func (t *tableModalState) redo() {
	if len(t.redoStack) == 0 {
		return
	}
	t.undoStack = append(t.undoStack, cloneTableCells(t.cells))
	last := t.redoStack[len(t.redoStack)-1]
	t.redoStack = t.redoStack[:len(t.redoStack)-1]
	t.cells = last
	t.ensureValidSelection()
}

func (t *tableModalState) formatTextileTable() string {
	t.ensureValidSelection()
	cols := t.colCount()
	var lines []string
	for rIdx, row := range t.cells {
		parts := make([]string, cols)
		for cIdx := range cols {
			val := strings.TrimSpace(row[cIdx])
			val = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "|", "\\|").Replace(val)
			if rIdx == 0 && t.hasHeader {
				parts[cIdx] = "_. " + val
			} else {
				parts[cIdx] = " " + val + " "
			}
		}
		lines = append(lines, "|"+strings.Join(parts, "|")+"|")
	}
	return strings.Join(lines, "\n")
}

func (m *model) tableModalView() {
	tm := &m.tableModal
	if tm.open {
		tm.ensureValidSelection()
	}

	buildMenu := func(menu *v.MenuItems, rIdx, cIdx int) {
		tm.selRow, tm.selCol = rIdx, cIdx
		if menu.Item("Insert row above（上方插入行）").Clicked() {
			tm.insertRowAbove()
		}
		if menu.Item("Insert row below（下方插入行）").Clicked() {
			tm.insertRowBelow()
		}
		menu.Separator()
		if menu.Item("Insert column left（左侧插入列）").Clicked() {
			tm.insertColLeft()
		}
		if menu.Item("Insert column right（右侧插入列）").Clicked() {
			tm.insertColRight()
		}
		menu.Separator()
		if menu.Item("Remove rows（删除当前行）").Disabled(len(tm.cells) <= 1).Clicked() {
			tm.removeRow()
		}
		if menu.Item("Remove columns（删除当前列）").Disabled(tm.colCount() <= 1).Clicked() {
			tm.removeCol()
		}
		menu.Separator()
		if menu.Item("Undo（撤销）").Disabled(len(tm.undoStack) == 0).Clicked() {
			tm.undo()
		}
		if menu.Item("Redo（重做）").Disabled(len(tm.redoStack) == 0).Clicked() {
			tm.redo()
		}
	}

	v.Modal(&tm.open, "表格", v.ModalSpec{Width: 700, Description: "编辑后插入 Textile 表格；右键单元格可增删行列与撤销/重做"}, func() {
		v.Column().FillWidth().Gap(10).Children(func() {
			v.Flow().FillWidth().Gap(6).Children(func() {
				v.Checkbox(&tm.hasHeader, "首行为表头")
				if components.Hand(components.LabelButton("上方插行", "表格上方插行").Outline().Height(26).PadX(8)).Clicked() {
					tm.insertRowAbove()
				}
				if components.Hand(components.LabelButton("下方插行", "表格下方插行").Outline().Height(26).PadX(8)).Clicked() {
					tm.insertRowBelow()
				}
				if components.Hand(components.LabelButton("左侧插列", "表格左侧插列").Outline().Height(26).PadX(8)).Clicked() {
					tm.insertColLeft()
				}
				if components.Hand(components.LabelButton("右侧插列", "表格右侧插列").Outline().Height(26).PadX(8)).Clicked() {
					tm.insertColRight()
				}
				if components.Hand(components.LabelButton("删行", "表格删行").Outline().Height(26).PadX(8).Disabled(len(tm.cells) <= 1)).Clicked() {
					tm.removeRow()
				}
				if components.Hand(components.LabelButton("删列", "表格删列").Outline().Height(26).PadX(8).Disabled(tm.colCount() <= 1)).Clicked() {
					tm.removeCol()
				}
				if components.Hand(components.LabelButton("撤销", "表格撤销").Ghost().Height(26).PadX(8).Disabled(len(tm.undoStack) == 0)).Clicked() {
					tm.undo()
				}
				if components.Hand(components.LabelButton("重做", "表格重做").Ghost().Height(26).PadX(8).Disabled(len(tm.redoStack) == 0)).Clicked() {
					tm.redo()
				}
			})

			cols := tm.colCount()
			const cellW float32 = 128
			gridW := float32(max(1, cols))*cellW + 2
			v.Scroll().FillWidth().MaxHeight(320).Sideways().AlwaysScrollbars().Background(theme.Faint).Radius(6).Pad(8).PadRight(14).PadBottom(14).Children(func() {
				v.Column().Width(gridW).Shrink(0).Gap(0).Border(1, theme.Border).Background(theme.White).Children(func() {
					for rIdx := range tm.cells {
						v.Key(fmt.Sprintf("tbl-row-%d", rIdx))
						v.Row().Gap(0).Children(func() {
							for cIdx := range tm.cells[rIdx] {
								v.Key(fmt.Sprintf("tbl-cell-%d-%d", rIdx, cIdx))
								selected := rIdx == tm.selRow && cIdx == tm.selCol
								bg := theme.White
								borderColor := theme.Border
								if rIdx == 0 && tm.hasHeader {
									bg = theme.Faint
								}
								if selected {
									borderColor = theme.Accent
								}
								cellBox := v.Row().Width(cellW).Shrink(0).Background(bg).Border(1, borderColor).Pad(2)
								var tf v.Box
								cellBox.Children(func() {
									label := fmt.Sprintf("单元格 R%dC%d", rIdx+1, cIdx+1)
									prev := tm.cells[rIdx][cIdx]
									tf = v.TextField(&tm.cells[rIdx][cIdx], label, "").FillWidth()
									if tf.State().Focused {
										tm.selRow, tm.selCol = rIdx, cIdx
									}
									if tm.cells[rIdx][cIdx] != prev {
										// 仅当单元格发生变更时记录一次撤销点（保留旧值）
										oldVal := prev
										snap := cloneTableCells(tm.cells)
										snap[rIdx][cIdx] = oldVal
										tm.undoStack = append(tm.undoStack, snap)
										if len(tm.undoStack) > 40 {
											tm.undoStack = tm.undoStack[1:]
										}
										tm.redoStack = nil
									}
								})
								v.ContextMenu(tf, func(menu *v.MenuItems) {
									buildMenu(menu, rIdx, cIdx)
								})
							}
						})
					}
				})
			})
			components.Small(fmt.Sprintf("当前 %d 行 × %d 列 · 选中第 %d 行第 %d 列（右键单元格可更多操作）", len(tm.cells), cols, tm.selRow+1, tm.selCol+1))
		})
	}, func() {
		if components.Secondary("取消") {
			tm.open = false
		}
		if components.Hand(components.LabelButton("插入表格", "插入表格").Primary()).Clicked() {
			if tm.target != nil {
				snippet := tm.formatTextileTable()
				if tm.syncSt != nil {
					src := *tm.target
					if ed := tm.syncSt.field.GetEditor(); ed != nil {
						src = ed.String()
					}
					total := utf8.RuneCountInString(src)
					caret := min(max(tm.caret, 0), total)
					bPos := runeSliceToByteOffset(src, caret)
					prefix := ""
					if bPos > 0 && src[bPos-1] != '\n' {
						prefix = "\n"
					}
					suffix := "\n"
					if bPos < len(src) && src[bPos] == '\n' {
						suffix = ""
					}
					next := src[:bPos] + prefix + snippet + suffix + src[bPos:]
					newCaret := caret + utf8.RuneCountInString(prefix+snippet+suffix)
					commitEditorText(tm.syncSt, tm.target, next, newCaret, newCaret)
				} else {
					appendTextileSnippet(tm.target, snippet)
				}
			}
			tm.open = false
		}
	})
}
