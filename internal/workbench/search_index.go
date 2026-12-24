package workbench

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	r "reddesk/internal/redmine"
)

// Build the normalized text in one allocation, preserving the same field
// boundaries as the display filter and avoiding case lookup for Han ideographs.
func searchText(x r.Row) string {
	fields := [...]string{x.Title, x.Owner, x.State, x.Priority, x.Project, x.Kind}
	var buf [22]byte
	var suffix []byte
	if x.ID != 0 {
		buf[0], buf[1] = ' ', '#'
		suffix = strconv.AppendInt(buf[:2], int64(x.ID), 10)
	}
	size := len(fields) - 1 + len(suffix)
	for _, field := range fields {
		size += len(field)
	}
	var out strings.Builder
	out.Grow(size)
	for i, field := range fields {
		if i > 0 {
			out.WriteByte(' ')
		}
		for _, ch := range field {
			switch {
			case ch >= 'A' && ch <= 'Z':
				out.WriteByte(byte(ch + 'a' - 'A'))
			case ch < 128:
				out.WriteByte(byte(ch))
			case ch >= 0x4e00 && ch <= 0x9fff:
				out.WriteRune(ch)
			default:
				out.WriteRune(unicode.ToLower(ch))
			}
		}
	}
	out.Write(suffix)
	return out.String()
}

// A restored snapshot has rows but no derived indexes. Build the key set
// once on the first continuation, then only visit incoming rows.
func (b *SearchBucket) appendPage(rows []r.Row, index []string) {
	if len(rows) == 0 {
		return
	}
	if b.seen == nil {
		b.seen = make(map[string]struct{}, len(b.Rows)+len(rows))
		for _, x := range b.Rows {
			b.seen[x.Key()] = struct{}{}
		}
	}
	for i, x := range rows {
		key := x.Key()
		if _, ok := b.seen[key]; ok {
			continue
		}
		b.seen[key] = struct{}{}
		if len(b.index) == len(b.Rows) {
			b.index = append(b.index, index[i])
		}
		b.filteredTerm = ""
		b.Rows = append(b.Rows, x)
	}
}

// FilteredRows caches the loaded-page filter so rendering a frame does not rescan rows.
func (b *SearchBucket) FilteredRows(local string) []r.Row {
	if local == "" {
		return b.Rows
	}
	term := strings.ToLower(strings.TrimSpace(local))
	if term == "" {
		return b.Rows
	}
	if b.filteredTerm != term || len(b.index) != len(b.Rows) {
		// Snapshot restoration can supply rows without an index.
		b.index = slices.Grow(b.index, len(b.Rows)-len(b.index))
		for _, x := range b.Rows[len(b.index):] {
			b.index = append(b.index, searchText(x))
		}
		b.filteredTerm = term
		b.matches = slices.Grow(b.matches[:0], len(b.Rows))
		for i, text := range b.index {
			if strings.Contains(text, term) {
				b.matches = append(b.matches, i)
			}
		}
		b.allMatched = len(b.matches) == len(b.Rows)
		if !b.allMatched {
			b.filtered = slices.Grow(b.filtered[:0], len(b.matches))
			for _, i := range b.matches {
				b.filtered = append(b.filtered, b.Rows[i])
			}
		}
	}
	if b.allMatched {
		return b.Rows
	}
	return b.filtered
}
