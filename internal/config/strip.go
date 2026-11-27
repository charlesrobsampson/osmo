package config

import "bytes"

var bom = []byte{0xEF, 0xBB, 0xBF}

// Strip turns JSONC into JSON: every comment, and a leading byte order mark,
// becomes spaces. The text keeps its length and its line breaks, so a byte
// offset or a line number in the result is the same in the file. Quotes are
// tracked, so "http://x" holds no comment.
func Strip(src []byte) ([]byte, error) {
	out := bytes.Clone(src)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' && out[i] != '\r' {
				out[i] = ' '
			}
		}
	}
	i := 0
	if bytes.HasPrefix(out, bom) {
		blank(0, len(bom))
		i = len(bom)
	}
	for i < len(out) {
		switch {
		case out[i] == '"':
			for i++; i < len(out) && out[i] != '"'; i++ {
				if out[i] == '\\' {
					i++
				}
			}
			i++
		case bytes.HasPrefix(out[i:], []byte("//")):
			end := bytes.IndexByte(out[i:], '\n')
			if end < 0 {
				end = len(out) - i
			}
			blank(i, i+end)
			i += end
		case bytes.HasPrefix(out[i:], []byte("/*")):
			end := bytes.Index(out[i+2:], []byte("*/"))
			if end < 0 {
				return nil, &Error{Line: lineAt(out, i), Msg: "comment is never closed"}
			}
			blank(i, i+2+end+2)
			i += 2 + end + 2
		default:
			i++
		}
	}
	return out, nil
}

// lineAt is the 1-based line of the byte at offset.
func lineAt(text []byte, offset int) int {
	return 1 + bytes.Count(text[:min(max(offset, 0), len(text))], []byte("\n"))
}
