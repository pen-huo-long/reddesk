package ui

import (
	"strings"
	"unicode"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	md "github.com/vivaui/viva/ui/markdown"

	"reddesk/internal/ui/theme"
)

func richMarkdownLook(base gfx.Theme) md.Look {
	look := components.MarkdownLookFor(base)
	if theme.Dark {
		look.Code[md.CodeComment] = gfx.RGB(148, 163, 184)
		look.Code[md.CodeString] = gfx.RGB(134, 239, 172)
		look.Code[md.CodeNumber] = gfx.RGB(253, 186, 116)
		look.Code[md.CodeKeyword] = gfx.RGB(216, 180, 254)
		look.Code[md.CodeFunction] = gfx.RGB(147, 197, 253)
		look.Code[md.CodeVariable] = gfx.RGB(249, 168, 212)
		look.Code[md.CodeFlag] = gfx.RGB(103, 232, 249)
		look.Code[md.CodeKey] = gfx.RGB(125, 211, 252)
		look.Code[md.CodeAdded] = gfx.RGB(74, 222, 128)
		look.Code[md.CodeRemoved] = gfx.RGB(248, 113, 113)
		return look
	}
	look.Code[md.CodeComment] = gfx.RGB(100, 116, 139) // slate gray
	look.Code[md.CodeString] = gfx.RGB(21, 128, 61)    // green
	look.Code[md.CodeNumber] = gfx.RGB(180, 83, 9)     // amber
	look.Code[md.CodeKeyword] = gfx.RGB(147, 51, 234)  // purple
	look.Code[md.CodeFunction] = gfx.RGB(29, 78, 216)  // blue
	look.Code[md.CodeVariable] = gfx.RGB(190, 24, 93)  // rose
	look.Code[md.CodeFlag] = gfx.RGB(14, 116, 144)     // cyan
	look.Code[md.CodeKey] = gfx.RGB(3, 105, 161)       // sky
	look.Code[md.CodeAdded] = gfx.RGB(22, 163, 74)     // green
	look.Code[md.CodeRemoved] = gfx.RGB(220, 38, 38)   // red
	return look
}

var (
	kwGo = map[string]bool{
		"break": true, "case": true, "chan": true, "const": true, "continue": true,
		"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
		"func": true, "go": true, "goto": true, "if": true, "import": true, "interface": true,
		"map": true, "package": true, "range": true, "return": true, "select": true,
		"struct": true, "switch": true, "type": true, "var": true,
		"true": true, "false": true, "nil": true, "iota": true,
		"error": true, "string": true, "bool": true, "int": true, "int64": true, "uint64": true, "byte": true,
	}
	kwC = map[string]bool{
		"auto": true, "bool": true, "break": true, "case": true, "catch": true, "char": true,
		"class": true, "const": true, "constexpr": true, "continue": true, "default": true,
		"delete": true, "do": true, "double": true, "else": true, "enum": true, "explicit": true,
		"extern": true, "false": true, "float": true, "for": true, "friend": true, "goto": true,
		"if": true, "inline": true, "int": true, "long": true, "namespace": true, "new": true,
		"noexcept": true, "nullptr": true, "NULL": true, "operator": true, "override": true,
		"private": true, "protected": true, "public": true, "return": true, "short": true,
		"signed": true, "sizeof": true, "static": true, "struct": true, "switch": true,
		"template": true, "this": true, "throw": true, "true": true, "try": true, "typedef": true,
		"typename": true, "union": true, "unsigned": true, "using": true, "virtual": true,
		"void": true, "volatile": true, "while": true, "size_t": true, "uint32_t": true, "uint64_t": true,
		"int32_t": true, "int64_t": true, "std": true,
	}
	kwPy = map[string]bool{
		"and": true, "as": true, "assert": true, "async": true, "await": true, "break": true,
		"class": true, "continue": true, "def": true, "del": true, "elif": true, "else": true,
		"except": true, "False": true, "finally": true, "for": true, "from": true, "global": true,
		"if": true, "import": true, "in": true, "is": true, "lambda": true, "None": true,
		"nonlocal": true, "not": true, "or": true, "pass": true, "raise": true, "return": true,
		"True": true, "try": true, "while": true, "with": true, "yield": true, "self": true,
	}
	kwSh = map[string]bool{
		"if": true, "then": true, "else": true, "elif": true, "fi": true, "for": true, "while": true,
		"until": true, "do": true, "done": true, "case": true, "esac": true, "in": true,
		"function": true, "return": true, "exit": true, "export": true, "local": true, "readonly": true,
		"unset": true, "set": true, "source": true, "echo": true, "cd": true, "grep": true,
		"sed": true, "awk": true, "cat": true, "ls": true, "sudo": true, "true": true, "false": true,
	}
	kwSQL = map[string]bool{
		"select": true, "from": true, "where": true, "insert": true, "into": true, "values": true,
		"update": true, "delete": true, "create": true, "table": true, "alter": true, "drop": true,
		"join": true, "left": true, "right": true, "inner": true, "outer": true, "on": true,
		"and": true, "or": true, "not": true, "null": true, "is": true, "in": true, "as": true,
		"order": true, "by": true, "group": true, "having": true, "limit": true, "offset": true,
		"distinct": true, "set": true, "asc": true, "desc": true, "count": true, "sum": true,
		"begin": true, "commit": true, "rollback": true, "index": true, "primary": true, "key": true,
	}
	kwJS = map[string]bool{
		"async": true, "await": true, "break": true, "case": true, "catch": true, "class": true,
		"const": true, "continue": true, "default": true, "delete": true, "else": true, "enum": true,
		"export": true, "extends": true, "false": true, "finally": true, "for": true, "from": true,
		"function": true, "if": true, "import": true, "in": true, "instanceof": true, "interface": true,
		"let": true, "new": true, "null": true, "of": true, "return": true, "static": true,
		"super": true, "switch": true, "this": true, "throw": true, "true": true, "try": true,
		"type": true, "typeof": true, "undefined": true, "var": true, "void": true, "while": true,
	}
)

func isWordStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isWordPart(b byte) bool {
	return isWordStart(b) || (b >= '0' && b <= '9')
}

func appendCodeRun(dst []md.CodeRun, start, end int, class md.CodeClass) []md.CodeRun {
	if end <= start || class == 0 {
		return dst
	}
	if n := len(dst); n > 0 && start < dst[n-1].End {
		return dst
	}
	return append(dst, md.CodeRun{Start: start, End: end, Class: class})
}

func highlightCodeLine(language, line string, dst []md.CodeRun) []md.CodeRun {
	if line == "" {
		return dst
	}
	lang := strings.ToLower(strings.TrimSpace(language))
	if idx := strings.IndexByte(lang, ' '); idx >= 0 {
		lang = lang[:idx]
	}

	// Diff / Patch 高亮
	if lang == "diff" || lang == "patch" {
		switch {
		case strings.HasPrefix(line, "@@"):
			return appendCodeRun(dst, 0, len(line), md.CodeFunction)
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			return appendCodeRun(dst, 0, len(line), md.CodeKey)
		case strings.HasPrefix(line, "+"):
			return appendCodeRun(dst, 0, len(line), md.CodeAdded)
		case strings.HasPrefix(line, "-"):
			return appendCodeRun(dst, 0, len(line), md.CodeRemoved)
		}
		return dst
	}

	// 未指定或通用 text 不做猜测着色；常见语言按规范规则高亮
	var keywords map[string]bool
	var lineComment string
	var hashComment, sqlComment, isShell, isSQL, isJSON, isYAML, isXML, isC, isGo bool
	switch lang {
	case "go", "golang":
		keywords, lineComment, isGo = kwGo, "//", true
	case "c", "cpp", "c++", "cc", "cxx", "h", "hpp", "java", "rust", "rs":
		keywords, lineComment, isC = kwC, "//", true
	case "js", "javascript", "ts", "typescript", "jsx", "tsx":
		keywords, lineComment = kwJS, "//"
	case "py", "python":
		keywords, hashComment = kwPy, true
	case "sh", "bash", "zsh", "shell", "console":
		keywords, hashComment, isShell = kwSh, true, true
	case "sql":
		keywords, sqlComment, isSQL = kwSQL, true, true
	case "json":
		keywords, isJSON = map[string]bool{"true": true, "false": true, "null": true}, true
	case "yaml", "yml", "ini", "toml", "conf":
		keywords, hashComment, isYAML = map[string]bool{"true": true, "false": true, "null": true}, true, true
	case "xml", "html", "htm", "svg":
		isXML = true
	default:
		// 未知语言仍提供轻量的注释/字符串识别（如无 class 的日志或 C/Shell 片段）
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
			return appendCodeRun(dst, strings.IndexByte(line, '#'), len(line), md.CodeComment)
		}
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "//") {
			return appendCodeRun(dst, strings.Index(line, "//"), len(line), md.CodeComment)
		}
		return dst
	}

	n := len(line)
	if isXML {
		for i := 0; i < n; {
			if strings.HasPrefix(line[i:], "<!--") {
				end := strings.Index(line[i+4:], "-->")
				if end < 0 {
					return appendCodeRun(dst, i, n, md.CodeComment)
				}
				dst = appendCodeRun(dst, i, i+4+end+3, md.CodeComment)
				i += 4 + end + 3
				continue
			}
			if line[i] == '<' {
				j := i + 1
				if j < n && (line[j] == '/' || line[j] == '?' || line[j] == '!') {
					j++
				}
				nameStart := j
				for j < n && (isWordPart(line[j]) || line[j] == ':' || line[j] == '-') {
					j++
				}
				if j > nameStart {
					dst = appendCodeRun(dst, i, j, md.CodeKeyword)
				}
				i = j
				continue
			}
			if line[i] == '"' || line[i] == '\'' {
				q := line[i]
				j := i + 1
				for j < n && line[j] != q {
					j++
				}
				if j < n {
					j++
				}
				dst = appendCodeRun(dst, i, j, md.CodeString)
				i = j
				continue
			}
			i++
		}
		return dst
	}

	if isYAML {
		trimmed := strings.TrimLeft(line, " \t")
		lead := len(line) - len(trimmed)
		if strings.HasPrefix(trimmed, "#") {
			return appendCodeRun(dst, lead, n, md.CodeComment)
		}
		if colon := strings.IndexByte(trimmed, ':'); colon > 0 && (colon+1 == len(trimmed) || trimmed[colon+1] == ' ') {
			keyPart := trimmed[:colon]
			if !strings.ContainsAny(keyPart, "\"'") {
				dst = appendCodeRun(dst, lead, lead+colon, md.CodeKey)
			}
		}
	}

	for i := 0; i < n; {
		ch := line[i]
		// 行注释
		if lineComment != "" && strings.HasPrefix(line[i:], lineComment) {
			return appendCodeRun(dst, i, n, md.CodeComment)
		}
		if sqlComment && strings.HasPrefix(line[i:], "--") {
			return appendCodeRun(dst, i, n, md.CodeComment)
		}
		if hashComment && ch == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
			return appendCodeRun(dst, i, n, md.CodeComment)
		}
		// C/C++ 预处理指令
		if isC && ch == '#' && strings.TrimSpace(line[:i]) == "" {
			j := i + 1
			for j < n && isWordPart(line[j]) {
				j++
			}
			dst = appendCodeRun(dst, i, j, md.CodeKeyword)
			i = j
			continue
		}
		// 字符串
		if ch == '"' || ch == '\'' || (ch == '`' && isGo) {
			q := ch
			j := i + 1
			for j < n {
				if q != '`' && line[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				if line[j] == q {
					j++
					break
				}
				j++
			}
			class := md.CodeString
			if isJSON {
				rest := strings.TrimLeft(line[j:], " \t")
				if strings.HasPrefix(rest, ":") {
					class = md.CodeKey
				}
			}
			dst = appendCodeRun(dst, i, j, class)
			i = j
			continue
		}
		// Shell 变量 $VAR / ${VAR}
		if isShell && ch == '$' && i+1 < n && (isWordStart(line[i+1]) || line[i+1] == '{') {
			j := i + 1
			if line[j] == '{' {
				for j < n && line[j] != '}' {
					j++
				}
				if j < n {
					j++
				}
			} else {
				for j < n && isWordPart(line[j]) {
					j++
				}
			}
			dst = appendCodeRun(dst, i, j, md.CodeVariable)
			i = j
			continue
		}
		// Shell flag (--flag / -f)
		if isShell && ch == '-' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') && i+1 < n && (line[i+1] == '-' || isWordStart(line[i+1])) {
			j := i + 1
			for j < n && (isWordPart(line[j]) || line[j] == '-') {
				j++
			}
			dst = appendCodeRun(dst, i, j, md.CodeFlag)
			i = j
			continue
		}
		// 数字
		if ch >= '0' && ch <= '9' && (i == 0 || !isWordPart(line[i-1])) {
			j := i + 1
			for j < n && (isWordPart(line[j]) || line[j] == '.') {
				j++
			}
			dst = appendCodeRun(dst, i, j, md.CodeNumber)
			i = j
			continue
		}
		// 标识符 / 关键字 / 函数名
		if isWordStart(ch) {
			j := i + 1
			for j < n && isWordPart(line[j]) {
				j++
			}
			word := line[i:j]
			lookup := word
			if isSQL {
				lookup = strings.ToLower(word)
			}
			switch {
			case keywords[lookup]:
				dst = appendCodeRun(dst, i, j, md.CodeKeyword)
			case !isYAML && !isJSON && j < n && line[j] == '(' && !unicode.IsSpace(rune(line[j])):
				dst = appendCodeRun(dst, i, j, md.CodeFunction)
			}
			i = j
			continue
		}
		i++
	}
	return dst
}
