package linkrouter

import (
	"net/url"
	"strconv"
	"strings"
)

// ParseTargetURL validates raw against baseURL and returns the canonical
// Redmine issue or Wiki URL that RedDesk supports opening directly.
//
// Supported forms:
//   - reddesk://open?url=<encoded http(s) URL>
//   - reddesk://issues/<id>[#note-N] or reddesk://issue/<id>[#note-N]
//   - http(s)://<base host>/<base path>/issues/<id>[#note-N]
//   - http(s)://<base host>/<base path>/issues[?<filters>]
//   - http(s)://<base host>/<base path>/projects/<slug>/issues[?<filters>]
//   - http(s)://<base host>/<base path>/projects/<slug>/wiki/<page>
func ParseTargetURL(raw, baseURL string) (targetURL string, supported bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return "", false
	}
	normBase := NormalizeBaseURL(baseURL)
	if normBase == "" {
		return "", false
	}
	base, err := url.Parse(normBase)
	if err != nil {
		return "", false
	}

	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "reddesk" {
		host := strings.ToLower(u.Host)
		switch host {
		case "open":
			inner := strings.TrimSpace(u.Query().Get("url"))
			if inner == "" {
				return "", false
			}
			// Guard against nested reddesk:// recursion.
			if iu, ierr := url.Parse(inner); ierr != nil || strings.EqualFold(iu.Scheme, "reddesk") {
				return "", false
			}
			return ParseTargetURL(inner, normBase)
		case "issues", "issue":
			idStr := strings.Trim(u.Path, "/")
			id, convErr := strconv.Atoi(idStr)
			if convErr != nil || id <= 0 {
				return "", false
			}
			out := normBase + "/issues/" + strconv.Itoa(id)
			if frag := normalizeNoteFragment(u.Fragment); frag != "" {
				out += "#" + frag
			}
			return out, true
		default:
			return "", false
		}
	}

	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.Host == "" || !strings.EqualFold(u.Host, base.Host) {
		return "", false
	}

	prefix := strings.TrimRight(base.Path, "/") + "/"
	if !strings.HasPrefix(u.Path, prefix) {
		return "", false
	}
	rel := strings.TrimPrefix(u.Path, prefix)
	// Some reverse proxies repeat the installation prefix in links.
	if base.Path != "" && !strings.HasPrefix(rel, "projects/") && !strings.HasPrefix(rel, "issues/") {
		rel = strings.TrimPrefix(rel, strings.TrimPrefix(prefix, "/"))
	}
	rel = strings.TrimSuffix(rel, "/")
	parts := strings.Split(rel, "/")

	if len(parts) == 2 && parts[0] == "issues" {
		id, convErr := strconv.Atoi(parts[1])
		if convErr != nil || id <= 0 {
			return "", false
		}
		out := normBase + "/issues/" + strconv.Itoa(id)
		if frag := normalizeNoteFragment(u.Fragment); frag != "" {
			out += "#" + frag
		} else if u.Fragment != "" {
			out += "#" + u.EscapedFragment()
		}
		return out, true
	}
	if (len(parts) == 1 && parts[0] == "issues") ||
		(len(parts) == 3 && parts[0] == "projects" && parts[1] != "" && parts[1] != "." && parts[1] != ".." && parts[2] == "issues") {
		if f := strings.TrimSpace(u.Query().Get("format")); f != "" && !strings.EqualFold(f, "html") {
			return "", false
		}
		out := normBase + "/" + rel
		if u.RawQuery != "" {
			out += "?" + u.RawQuery
		}
		return out + fragmentSuffix(u), true
	}
	if len(parts) == 4 && parts[0] == "projects" && parts[1] != "" && parts[2] == "wiki" && parts[3] != "" {
		return normBase + "/projects/" + parts[1] + "/wiki/" + parts[3] + fragmentSuffix(u), true
	}
	return "", false
}

func fragmentSuffix(u *url.URL) string {
	if u.Fragment == "" {
		return ""
	}
	return "#" + u.EscapedFragment()
}

func normalizeNoteFragment(fragment string) string {
	f := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(fragment)), "#")
	if !strings.HasPrefix(f, "note-") {
		return ""
	}
	n, err := strconv.Atoi(strings.TrimPrefix(f, "note-"))
	if err != nil || n <= 0 {
		return ""
	}
	return "note-" + strconv.Itoa(n)
}

// SplitDesktopExec splits an XDG Desktop Entry Exec string into argv,
// substituting %u/%U/%f/%F with targetURL and dropping other field codes.
func SplitDesktopExec(execLine, targetURL string) ([]string, bool) {
	execLine = strings.TrimSpace(execLine)
	if execLine == "" {
		return nil, false
	}
	var args []string
	var cur strings.Builder
	inToken := false
	inSingle := false
	inDouble := false
	replaced := false

	flush := func() {
		if inToken {
			tok := cur.String()
			args = append(args, tok)
			cur.Reset()
			inToken = false
		}
	}

	for i := 0; i < len(execLine); i++ {
		ch := execLine[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		if inDouble {
			if ch == '\\' && i+1 < len(execLine) {
				i++
				cur.WriteByte(execLine[i])
				continue
			}
			if ch == '"' {
				inDouble = false
				continue
			}
			if ch == '%' && i+1 < len(execLine) {
				next := execLine[i+1]
				i++
				switch next {
				case '%':
					cur.WriteByte('%')
				case 'u', 'U', 'f', 'F':
					cur.WriteString(targetURL)
					replaced = true
				default:
					// Drop other XDG field codes inside quotes.
				}
				continue
			}
			cur.WriteByte(ch)
			continue
		}
		if ch == ' ' || ch == '\t' {
			flush()
			continue
		}
		if ch == '\\' && i+1 < len(execLine) {
			inToken = true
			i++
			cur.WriteByte(execLine[i])
			continue
		}
		if ch == '\'' {
			inToken = true
			inSingle = true
			continue
		}
		if ch == '"' {
			inToken = true
			inDouble = true
			continue
		}
		if ch == '%' && i+1 < len(execLine) {
			next := execLine[i+1]
			i++
			switch next {
			case '%':
				inToken = true
				cur.WriteByte('%')
			case 'u', 'U', 'f', 'F':
				if !inToken {
					if targetURL != "" {
						args = append(args, targetURL)
					}
					replaced = true
				} else {
					cur.WriteString(targetURL)
					replaced = true
				}
			default:
				// Drop unknown/unsupported field codes (%i, %c, %k, etc.).
			}
			continue
		}
		inToken = true
		cur.WriteByte(ch)
	}
	if inSingle || inDouble {
		return nil, false
	}
	flush()
	if len(args) == 0 {
		return nil, false
	}
	if !replaced && targetURL != "" {
		args = append(args, targetURL)
	}
	return args, true
}
