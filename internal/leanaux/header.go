package leanaux

import "strings"

// splitHeader splits src after the line holding its last import, so helper
// code can go between the imports and the declarations.
//
// Not handling module, prelude or public/meta/all imports: golemma's own
// "import Lean" comes first, so Lean rejects them anyway, while "public" also
// starts declarations such as "public structure".
func splitHeader(src string) (head, body string) {
	end := 0 // byte offset just past the last imported name
	expectName := false
	i := 0
	for i < len(src) {
		switch {
		case isSpace(src[i]):
			i++
			continue
		case strings.HasPrefix(src[i:], "--"):
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				i = len(src)
			} else {
				i += j
			}
			continue
		case strings.HasPrefix(src[i:], "/-"):
			i = skipBlockComment(src, i)
			continue
		}
		j := i
		for j < len(src) && !isSpace(src[j]) {
			j++
		}
		switch tok := src[i:j]; {
		case expectName:
			expectName = false
			end = j
		case tok == "import":
			expectName = true
		default:
			return cutLine(src, end)
		}
		i = j
	}
	return cutLine(src, end)
}

func skipBlockComment(src string, i int) int {
	depth := 0
	for i < len(src) {
		switch {
		case strings.HasPrefix(src[i:], "/-"):
			depth++
			i += 2
		case strings.HasPrefix(src[i:], "-/"):
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return i
}

// cutLine splits src after the line containing byte offset end-1.
func cutLine(src string, end int) (string, string) {
	if end == 0 {
		return "", src
	}
	nl := strings.IndexByte(src[end:], '\n')
	if nl < 0 {
		return src, ""
	}
	cut := end + nl + 1
	return src[:cut], src[cut:]
}

// Not unicode.IsSpace: it would treat UTF-8 continuation bytes such as 0x85
// as spaces.
func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }
