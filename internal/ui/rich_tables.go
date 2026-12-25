package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
	v "github.com/vivaui/viva/ui"
	r "reddesk/internal/redmine"
	"reddesk/internal/ui/theme"
)

func isPipeTableRow(trimmed string) bool {
	return len(trimmed) >= 3 && strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") && strings.Count(trimmed, "|") >= 2
}

// Textile permits a cell to continue on subsequent lines, including a
// collapse block. Commit a row only after its final pipe, so an incomplete
// row cannot consume the next row, paragraph or section.
func readTableRows(lines []string, start int) ([]string, int) {
	var rows []string
	i := start
nextRow:
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "|") {
			break
		}
		if isPipeTableRow(line) {
			rows = append(rows, line)
			i++
			continue
		}
		inCollapse := false
		for end := i + 1; end < len(lines); end++ {
			part := strings.TrimSpace(lines[end])
			if inCollapse {
				if !strings.HasPrefix(part, "}}") {
					continue
				}
				inCollapse = false
			} else {
				if part == "" || strings.HasPrefix(part, "|") || heading.MatchString(part) ||
					htmlPreOpen.MatchString(part) || strings.HasPrefix(part, "~~~") || strings.HasPrefix(part, "```") {
					break
				}
				inCollapse = collapseOpen.MatchString(part)
			}
			if strings.HasSuffix(part, "|") {
				rows = append(rows, strings.TrimSpace(strings.Join(lines[i:end+1], "\n")))
				i = end + 1
				continue nextRow
			}
		}
		break
	}
	return rows, i
}

func splitTableCells(row string) []string {
	s := strings.TrimSpace(row)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	var cells []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			continue
		}
		if s[i] == '|' {
			cells = append(cells, s[start:i])
			start = i + 1
		}
	}
	cells = append(cells, s[start:])
	return cells
}

func isMarkdownTableSeparator(row string) bool {
	if !isPipeTableRow(row) {
		return false
	}
	cells := splitTableCells(row)
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if !mdTableSepCell.MatchString(c) {
			return false
		}
	}
	return true
}

type cellAttrs struct {
	text     string
	align    string
	isHeader bool
	color    gfx.Color
	hasColor bool
	bg       gfx.Color
	hasBg    bool
	colspan  int
	rowspan  int
}

func parseCellStyleValue(rawStyle, key string) (gfx.Color, bool) {
	target := strings.ToLower(strings.TrimSpace(key))
	for _, decl := range strings.Split(rawStyle, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok || strings.ToLower(strings.TrimSpace(k)) != target {
			continue
		}
		return parseColorToken(v)
	}
	return gfx.Color{}, false
}

func parseColorToken(raw string) (gfx.Color, bool) {
	val := strings.ToLower(strings.TrimSpace(raw))
	if val == "" {
		return gfx.Color{}, false
	}
	if c, ok := cssNamedColors[val]; ok {
		return c, true
	}
	if strings.HasPrefix(val, "#") {
		hx := val[1:]
		if len(hx) == 3 {
			hx = string([]byte{hx[0], hx[0], hx[1], hx[1], hx[2], hx[2]})
		}
		if len(hx) == 6 {
			rv, e1 := strconv.ParseUint(hx[0:2], 16, 8)
			gv, e2 := strconv.ParseUint(hx[2:4], 16, 8)
			bv, e3 := strconv.ParseUint(hx[4:6], 16, 8)
			if e1 == nil && e2 == nil && e3 == nil {
				return gfx.RGB(uint8(rv), uint8(gv), uint8(bv)), true
			}
		}
		return gfx.Color{}, false
	}
	if strings.HasPrefix(val, "rgb(") && strings.HasSuffix(val, ")") {
		parts := strings.Split(val[4:len(val)-1], ",")
		if len(parts) == 3 {
			rv, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			gv, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			bv, e3 := strconv.Atoi(strings.TrimSpace(parts[2]))
			if e1 == nil && e2 == nil && e3 == nil {
				return gfx.RGB(uint8(min(max(rv, 0), 255)), uint8(min(max(gv, 0), 255)), uint8(min(max(bv, 0), 255))), true
			}
		}
	}
	return gfx.Color{}, false
}

func parseTextileCellFull(raw string) cellAttrs {
	s := strings.TrimSpace(raw)
	out := cellAttrs{colspan: 1, rowspan: 1}
	if m := textileCellMod.FindString(s); m != "" {
		mod := m[:strings.IndexByte(m, '.')]
		out.isHeader = strings.Contains(mod, "_")
		switch {
		case strings.Contains(mod, "="):
			out.align = "center"
		case strings.Contains(mod, "<>"):
			out.align = "left"
		case strings.Contains(mod, ">"):
			out.align = "right"
		case strings.Contains(mod, "<"):
			out.align = "left"
		}
		// 提取 {color:...; background:...}
		for i := 0; i < len(mod); {
			if mod[i] == '{' {
				if end := strings.IndexByte(mod[i+1:], '}'); end >= 0 {
					styleStr := mod[i+1 : i+1+end]
					if c, ok := parseCellStyleValue(styleStr, "color"); ok {
						out.color, out.hasColor = c, true
					}
					if bg, ok := parseCellStyleValue(styleStr, "background"); ok {
						out.bg, out.hasBg = bg, true
					} else if bg, ok := parseCellStyleValue(styleStr, "background-color"); ok {
						out.bg, out.hasBg = bg, true
					}
					i += end + 2
					continue
				}
			}
			// 跨列 \N
			if mod[i] == '\\' {
				j := i + 1
				for j < len(mod) && mod[j] >= '0' && mod[j] <= '9' {
					j++
				}
				if j > i+1 {
					if n, err := strconv.Atoi(mod[i+1 : j]); err == nil && n > 1 {
						out.colspan = min(n, 20)
					}
					i = j
					continue
				}
			}
			// 跨行 /N
			if mod[i] == '/' {
				j := i + 1
				for j < len(mod) && mod[j] >= '0' && mod[j] <= '9' {
					j++
				}
				if j > i+1 {
					if n, err := strconv.Atoi(mod[i+1 : j]); err == nil && n > 1 {
						out.rowspan = min(n, 20)
					}
					i = j
					continue
				}
			}
			i++
		}
		s = strings.TrimSpace(s[len(m):])
	}
	out.text = s
	return out
}

func parseTextileCell(raw string) (text, align string, isHeader bool) {
	c := parseTextileCellFull(raw)
	return c.text, c.align, c.isHeader
}

func escapeTablePipe(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '|' && (i == 0 || s[i-1] != '\\') {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func convertTextileTable(block []string, ctx richContext) []string {
	type parsedCell struct {
		text  string
		align string
	}
	rows := make([][]parsedCell, 0, len(block))
	cols := 0
	for _, rawLine := range block {
		rawCells := splitTableCells(rawLine)
		row := make([]parsedCell, 0, len(rawCells))
		if len(rawCells) > 0 {
			for _, rc := range rawCells {
				txt, align, _ := parseTextileCell(rc)
				if ctx.allowMarkdown {
					txt = escapeTablePipe(transformInline(txt, ctx))
				} else {
					txt = escapeTablePipe(transformTextileInline(txt, ctx))
				}
				row = append(row, parsedCell{text: txt, align: align})
			}
		}
		if len(row) > cols {
			cols = len(row)
		}
		rows = append(rows, row)
	}
	if cols == 0 || len(rows) == 0 {
		return block
	}
	aligns := make([]string, cols)
	for _, row := range rows {
		for c := 0; c < len(row); c++ {
			if aligns[c] == "" && row[c].align != "" {
				aligns[c] = row[c].align
			}
		}
	}
	formatRow := func(row []parsedCell) string {
		parts := make([]string, cols)
		for c := 0; c < cols; c++ {
			if c < len(row) {
				parts[c] = strings.TrimSpace(row[c].text)
			}
		}
		return "| " + strings.Join(parts, " | ") + " |"
	}
	sep := make([]string, cols)
	for c := 0; c < cols; c++ {
		switch aligns[c] {
		case "center":
			sep[c] = ":---:"
		case "right":
			sep[c] = "---:"
		default:
			sep[c] = "---"
		}
	}
	out := make([]string, 0, len(rows)+1)
	out = append(out, formatRow(rows[0]))
	out = append(out, "| "+strings.Join(sep, " | ")+" |")
	for _, row := range rows[1:] {
		out = append(out, formatRow(row))
	}
	return out
}

func formatMarkdownTableBlock(block []string, ctx richContext) []string {
	out := make([]string, 0, len(block))
	for i, line := range block {
		if i == 1 {
			out = append(out, line)
			continue
		}
		cells := splitTableCells(line)
		parts := make([]string, len(cells))
		for c, cell := range cells {
			parts[c] = strings.TrimSpace(escapeTablePipe(transformInline(strings.TrimSpace(cell), ctx)))
		}
		out = append(out, "| "+strings.Join(parts, " | ")+" |")
	}
	return out
}

type tableCell struct {
	text     string
	align    string
	isHeader bool
	color    gfx.Color
	hasColor bool
	bg       gfx.Color
	hasBg    bool
	colspan  int
	rowspan  int
	covered  bool
	covTop   bool // true 表示该占位格被上方 rowspan 覆盖（不应画上边框）
}

func parseRichTableBlock(block []string, allowMarkdown bool) [][]tableCell {
	return parseRichTableBlockWithRefs(block, allowMarkdown, nil)
}

func parseRichTableBlockWithRefs(block []string, allowMarkdown bool, issueRefs map[int]r.IssueBrief) [][]tableCell {
	if len(block) == 0 {
		return nil
	}
	isGFM := allowMarkdown && len(block) >= 2 && isMarkdownTableSeparator(block[1])
	var colAligns []string
	if isGFM {
		sepCells := splitTableCells(block[1])
		colAligns = make([]string, len(sepCells))
		for c, sc := range sepCells {
			t := strings.TrimSpace(sc)
			switch {
			case strings.HasPrefix(t, ":") && strings.HasSuffix(t, ":"):
				colAligns[c] = "center"
			case strings.HasSuffix(t, ":"):
				colAligns[c] = "right"
			default:
				colAligns[c] = "left"
			}
		}
	}
	rawRows := make([][]tableCell, 0, len(block))
	for rIdx, rawLine := range block {
		if isGFM && rIdx == 1 {
			continue
		}
		rawCells := splitTableCells(rawLine)
		row := make([]tableCell, 0, len(rawCells))
		for cIdx, rc := range rawCells {
			if isGFM {
				align := ""
				if cIdx < len(colAligns) {
					align = colAligns[cIdx]
				}
				row = append(row, tableCell{text: strings.TrimSpace(rc), align: align, isHeader: rIdx == 0, colspan: 1, rowspan: 1})
			} else {
				ca := parseTextileCellFull(rc)
				if rIdx == 0 && !ca.hasBg {
					ca.isHeader = true
				}
				row = append(row, tableCell{
					text:     ca.text,
					align:    ca.align,
					isHeader: ca.isHeader,
					color:    ca.color,
					hasColor: ca.hasColor,
					bg:       ca.bg,
					hasBg:    ca.hasBg,
					colspan:  ca.colspan,
					rowspan:  ca.rowspan,
				})
			}
		}
		rawRows = append(rawRows, row)
	}
	if len(rawRows) == 0 {
		return nil
	}

	// 处理问题宏 next-td-state：若当前格含 next-td-state 且下一格为空，填入工单状态
	if len(issueRefs) > 0 {
		for ri := range rawRows {
			for ci := 0; ci+1 < len(rawRows[ri]); ci++ {
				if strings.Contains(strings.ToLower(rawRows[ri][ci].text), "next-td-state") && strings.TrimSpace(rawRows[ri][ci+1].text) == "" {
					if sm := issueMacroRe.FindStringSubmatch(rawRows[ri][ci].text); sm != nil {
						if id, err := strconv.Atoi(sm[1]); err == nil && id > 0 {
							if brief, ok := issueRefs[id]; ok && strings.TrimSpace(brief.Status) != "" {
								rawRows[ri][ci+1].text = brief.Status
							}
						}
					}
				}
			}
		}
	}

	// 展开 colspan / rowspan 到二维网格，确定真实列数
	numRows := len(rawRows)
	grid := make([][]tableCell, numRows)
	maxCols := 0
	for ri := 0; ri < numRows; ri++ {
		col := 0
		for _, cell := range rawRows[ri] {
			for col < len(grid[ri]) && grid[ri][col].covered {
				col++
			}
			cs := max(cell.colspan, 1)
			rs := max(cell.rowspan, 1)
			if ri+rs > numRows {
				rs = numRows - ri
			}
			needCols := col + cs
			if needCols > maxCols {
				maxCols = needCols
			}
			for r := ri; r < ri+rs; r++ {
				for len(grid[r]) < needCols {
					grid[r] = append(grid[r], tableCell{colspan: 1, rowspan: 1})
				}
			}
			placed := cell
			placed.colspan = cs
			placed.rowspan = rs
			grid[ri][col] = placed
			for r := ri; r < ri+rs; r++ {
				for c := col; c < col+cs; c++ {
					if r == ri && c == col {
						continue
					}
					grid[r][c] = tableCell{covered: true, covTop: r > ri, colspan: 1, rowspan: 1}
				}
			}
			col += cs
		}
	}
	if maxCols == 0 {
		return nil
	}
	for ri := range grid {
		for len(grid[ri]) < maxCols {
			grid[ri] = append(grid[ri], tableCell{colspan: 1, rowspan: 1})
		}
	}
	return grid
}

func plainCellText(raw string) string {
	s := strings.TrimSpace(raw)
	s = textileSpan.ReplaceAllString(s, "$2")
	s = textileLink.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("*", "", "_", "", "+", "", "-", "").Replace(s)
	return strings.TrimSpace(s)
}

func computeTableColWidths(rows [][]tableCell, maxTableW float32) ([]float32, float32) {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return nil, 0
	}
	cols := len(rows[0])
	colWidths := make([]float32, cols)
	minWidths := make([]float32, cols)
	var minimum float32
	for c := 0; c < cols; c++ {
		var maxW float32 = 48
		minWidths[c] = 36
		for ri := 0; ri < len(rows); ri++ {
			cell := rows[ri][c]
			if cell.covered || cell.colspan > 1 {
				continue
			}
			if strings.Contains(cell.text, "{{collapse") {
				// Leave room for the arrow and two CJK characters.
				minWidths[c] = 68
			}
			txt := plainCellText(cell.text)
			if txt == "" {
				continue
			}
			var lineMax float32
			for _, ln := range strings.Split(txt, "\n") {
				w := estimateTextWidth(strings.TrimSpace(ln), 14)
				if cell.isHeader || ri == 0 {
					w *= 1.08
				}
				if w > lineMax {
					lineMax = w
				}
			}
			need := lineMax + 24
			if need > maxW {
				maxW = need
			}
		}
		colWidths[c] = min(max(maxW, minWidths[c]), 360)
		minimum += minWidths[c]
	}
	// 处理跨列 colspan 单元格的最小宽度需求
	for ri := 0; ri < len(rows); ri++ {
		for ci := 0; ci < cols; ci++ {
			cell := rows[ri][ci]
			if cell.covered || cell.colspan <= 1 {
				continue
			}
			span := min(cell.colspan, cols-ci)
			var curSum float32
			for k := ci; k < ci+span; k++ {
				curSum += colWidths[k]
			}
			need := estimateTextWidth(plainCellText(cell.text), 14) + 24
			if need > curSum {
				extra := (need - curSum) / float32(span)
				for k := ci; k < ci+span; k++ {
					colWidths[k] += extra
				}
			}
		}
	}
	borderTotal := float32(cols-1) + 2
	var sumW float32
	for _, w := range colWidths {
		sumW += w
	}
	totalW := sumW + borderTotal
	if maxTableW > 0 && totalW > maxTableW {
		avail := max(maxTableW-borderTotal, float32(cols)*36)
		// Reserve each column's minimum before scaling. Clamping afterwards
		// lets wide tables overflow the viewport when many columns are short.
		if avail < minimum {
			minimum = float32(cols) * 36
			for i := range minWidths {
				minWidths[i] = 36
			}
		}
		scale := (avail - minimum) / (sumW - minimum)
		sumW = 0
		for i := range colWidths {
			colWidths[i] = minWidths[i] + (colWidths[i]-minWidths[i])*scale
			sumW += colWidths[i]
		}
		totalW = sumW + borderTotal
	}
	return colWidths, totalW
}

func isPlainTableCell(txt string) bool {
	if txt == "" {
		return true
	}
	if strings.ContainsAny(txt, "*_+~^@%!\":#[<\\`\n") {
		return false
	}
	if strings.Contains(txt, "://") || strings.Contains(txt, " -") || strings.HasPrefix(txt, "-") {
		return false
	}
	return true
}

func (m *model) renderBorderedTable(state *tabViewState, idPrefix string, seg *richSegment, ctx richContext, attachments []r.Attachment, bodyWidth float32) {
	rows := seg.tableRows
	if len(rows) == 0 {
		return
	}
	cols := len(rows[0])
	if cols == 0 {
		return
	}
	availW := bodyWidth - 4
	if availW <= 80 {
		if strings.HasPrefix(idPrefix, "编辑器预览-") {
			availW = 500
		} else {
			availW = 760
		}
	}
	if seg.tableColWidths == nil || seg.tableColAvailW != availW {
		seg.tableColWidths, seg.tableTotalW = computeTableColWidths(rows, availW)
		seg.tableColAvailW = availW
	}
	colWidths, totalW := seg.tableColWidths, seg.tableTotalW
	spanWidth := func(ci, span int) float32 {
		var w float32
		for k := ci; k < ci+span && k < len(colWidths); k++ {
			w += colWidths[k]
		}
		if span > 1 {
			w += float32(span - 1)
		}
		return w
	}
	v.Column().Width(totalW).Shrink(0).Border(1, theme.Border).Radius(6).Children(func() {
		for ri, row := range rows {
			if ri > 0 {
				// 分割线逐列绘制，使跨行 rowspan 单元格视觉上贯通
				v.Row().FillWidth().Height(1).Children(func() {
					for ci := 0; ci < cols; {
						cell := row[ci]
						span := max(cell.colspan, 1)
						if ci+span > cols {
							span = cols - ci
						}
						if ci > 0 {
							v.Column().Width(1).Shrink(0).Background(theme.Border)
						}
						bg := theme.Border
						if cell.covered && cell.covTop {
							bg = theme.White
						}
						v.Column().Width(spanWidth(ci, span)).Shrink(0).Background(bg)
						ci += span
					}
				})
			}
			rowBox := v.Row().FillWidth().Items(v.Stretch)
			rowBox.Children(func() {
				for ci := 0; ci < cols; ci++ {
					cell := row[ci]
					if cell.covered && !cell.covTop {
						continue
					}
					if ci > 0 {
						v.Column().Width(1).Shrink(0).Background(theme.Border)
					}
					span := max(cell.colspan, 1)
					if ci+span > cols {
						span = cols - ci
					}
					padX := float32(10)
					if cols >= 8 {
						padX = 4
					}
					cBox := v.Column().Width(spanWidth(ci, span)).Shrink(0).PadX(padX).PadY(6).Justify(v.Center)
					if cell.hasBg {
						cBox = cBox.Background(cell.bg)
					} else if cell.isHeader || ri == 0 {
						cBox = cBox.Background(theme.Faint)
					}
					if cell.covered && cell.covTop {
						cBox.Children(func() { v.Text(" ").FontSize(14) })
						continue
					}
					cBox.Children(func() {
						txt := strings.TrimSpace(cell.text)
						if txt == "" {
							v.Text(" ").FontSize(14)
							return
						}
						if cell.isHeader && cell.align == "" {
							cell.align = "center"
						}
						alignBox := v.Row().FillWidth()
						switch cell.align {
						case "center":
							alignBox = alignBox.Justify(v.Center)
						case "right":
							alignBox = alignBox.Justify(v.End)
						}
						alignBox.Children(func() {
							sep := "\t"
							if ci == 0 {
								sep = "\n"
							}
							if isPlainTableCell(txt) {
								t := v.Wrap(txt).FontSize(14)
								if cell.align == "center" || cell.align == "right" {
									t = t.MaxWidth(max(spanWidth(ci, span)-2*padX, 24))
								} else {
									t = t.FillWidth()
								}
								if cell.isHeader || ri == 0 {
									t = t.Bold()
								}
								if cell.hasColor {
									t = t.Color(cell.color)
								}
								state.read.selection.include(t, txt, sep)
								return
							}
							cellSrc := txt
							if cell.hasColor && !strings.Contains(cellSrc, "%{") {
								cellSrc = fmt.Sprintf("%%{color:#%02x%02x%02x}%s%%", cell.color.Red, cell.color.Green, cell.color.Blue, cellSrc)
							}
							if cell.isHeader && !strings.HasPrefix(txt, "*") && !strings.Contains(txt, "\n") && !cell.hasColor {
								cellSrc = "*" + cellSrc + "*"
							}
							cellID := fmt.Sprintf("%s-r%dc%d", idPrefix, ri, ci)
							cellCtx := ctx
							cellCtx.selectionSep = sep
							cellCtx.attachments = attachments
							if strings.Contains(txt, "{{collapse") {
								cellCtx.inTable = true
								m.rich(state, cellID, txt, cellCtx, attachments)
							} else {
								m.richBlock(state, cellID, cellSrc, cellCtx, attachments, 14, 21)
							}
						})
					})
				}
			})
		}
	})
}
