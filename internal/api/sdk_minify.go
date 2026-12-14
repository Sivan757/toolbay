package api

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"
)

var (
	sdkJSGzip   []byte
	pwaSWJSGzip []byte
)

func init() {
	if len(sdkJS) > 0 {
		sdkJS = MinifyJS(sdkJS)
		sdkHash = computeSDKHash(sdkJS)
		sdkJSGzip = gzipBytes(sdkJS)
	}
	if len(pwaSWJS) > 0 {
		pwaSWJS = MinifyJS(pwaSWJS)
		pwaSWHash = computeSDKHash(pwaSWJS)
		pwaSWJSGzip = gzipBytes(pwaSWJS)
	}
}

func isJSIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$' || b >= 0x80
}

func isJSIdentCont(b byte) bool {
	return isJSIdentStart(b) || (b >= '0' && b <= '9')
}

func isRegexKeyword(kw string) bool {
	switch kw {
	case "return", "throw", "case", "delete", "void", "typeof", "in", "instanceof", "new", "else", "do", "await", "yield":
		return true
	default:
		return false
	}
}

func canDropNewlineAfter(b byte, wasIncDec bool) bool {
	if wasIncDec {
		return false
	}
	switch b {
	case '{', '(', '[', ',', ';', ':', '=', '?', '&', '|':
		return true
	default:
		return false
	}
}

// MinifyJS performs a safe lexical JavaScript minification preserving strings, template literals, regexes, and ASI boundaries.
func MinifyJS(src []byte) []byte {
	n := len(src)
	if n == 0 {
		return nil
	}
	out := make([]byte, 0, n)
	var (
		pendingSpace   bool
		pendingNewline bool
		canRegex       = true
		lastOutByte    byte
		hasLastOut     bool
		lastIncDec     bool
		tmplStack      []int // brace depth inside ${...} for nested template literals
	)

	flushWS := func(nextCh byte, nextIsKeywordOrIdent bool) {
		if pendingNewline {
			if !hasLastOut || canDropNewlineAfter(lastOutByte, lastIncDec) {
				if pendingSpace && hasLastOut && lastOutByte == ':' {
					out = append(out, ' ')
				}
			} else if nextCh == '}' {
				// Block-closing brace does not require a preceding newline.
			} else {
				out = append(out, '\n')
				lastOutByte = '\n'
			}
			pendingNewline = false
			pendingSpace = false
			return
		}
		if pendingSpace && hasLastOut {
			needSpace := false
			if isJSIdentCont(lastOutByte) && (isJSIdentCont(nextCh) || nextIsKeywordOrIdent) {
				needSpace = true
			} else if lastOutByte == ':' {
				needSpace = true
			} else if (lastOutByte == '+' && nextCh == '+') ||
				(lastOutByte == '-' && nextCh == '-') ||
				(lastOutByte == '/' && (nextCh == '*' || nextCh == '/')) {
				needSpace = true
			}
			if needSpace {
				out = append(out, ' ')
				lastOutByte = ' '
			}
			pendingSpace = false
		}
	}

	emitByte := func(b byte) {
		out = append(out, b)
		lastOutByte = b
		hasLastOut = true
	}

	// scanTemplateText continues reading template literal text after ` or closing }.
	scanTemplateText := func(start int) int {
		i := start
		for i < n {
			b := src[i]
			if b == '\\' {
				emitByte(b)
				i++
				if i < n {
					emitByte(src[i])
					i++
				}
				continue
			}
			if b == '$' && i+1 < n && src[i+1] == '{' {
				emitByte('$')
				emitByte('{')
				tmplStack = append(tmplStack, 1)
				canRegex = true
				lastIncDec = false
				return i + 2
			}
			emitByte(b)
			i++
			if b == '`' {
				canRegex = false
				lastIncDec = false
				return i
			}
		}
		return i
	}

	i := 0
	for i < n {
		b := src[i]

		// Horizontal whitespace
		if b == ' ' || b == '\t' || b == '\r' {
			pendingSpace = true
			i++
			continue
		}
		// Newlines
		if b == '\n' {
			pendingNewline = true
			pendingSpace = false
			i++
			continue
		}

		// Single-line comment
		if b == '/' && i+1 < n && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}

		// Block comment
		if b == '/' && i+1 < n && src[i+1] == '*' {
			i += 2
			sawNL := false
			for i < n {
				if src[i] == '\n' {
					sawNL = true
				}
				if src[i] == '*' && i+1 < n && src[i+1] == '/' {
					i += 2
					break
				}
				i++
			}
			if sawNL {
				pendingNewline = true
			} else {
				pendingSpace = true
			}
			continue
		}

		// String literals ('...' or "...")
		if b == '\'' || b == '"' {
			flushWS(b, false)
			quote := b
			emitByte(quote)
			i++
			for i < n {
				c := src[i]
				emitByte(c)
				i++
				if c == '\\' && i < n {
					emitByte(src[i])
					i++
					continue
				}
				if c == quote {
					break
				}
			}
			canRegex = false
			lastIncDec = false
			continue
		}

		// Template literal (`...`)
		if b == '`' {
			flushWS(b, false)
			emitByte('`')
			i = scanTemplateText(i + 1)
			continue
		}

		// Regex literal (/pattern/flags)
		if b == '/' && canRegex {
			flushWS(b, false)
			emitByte('/')
			i++
			inClass := false
			for i < n {
				c := src[i]
				emitByte(c)
				i++
				if c == '\\' && i < n {
					emitByte(src[i])
					i++
					continue
				}
				if c == '[' {
					inClass = true
					continue
				}
				if c == ']' && inClass {
					inClass = false
					continue
				}
				if c == '/' && !inClass {
					break
				}
			}
			for i < n && isJSIdentStart(src[i]) {
				emitByte(src[i])
				i++
			}
			canRegex = false
			lastIncDec = false
			continue
		}

		// Identifiers / keywords
		if isJSIdentStart(b) {
			start := i
			i++
			for i < n && isJSIdentCont(src[i]) {
				i++
			}
			ident := string(src[start:i])
			flushWS(b, true)
			out = append(out, ident...)
			lastOutByte = ident[len(ident)-1]
			hasLastOut = true
			canRegex = isRegexKeyword(ident)
			lastIncDec = false
			continue
		}

		// Numeric literals
		if b >= '0' && b <= '9' {
			start := i
			i++
			for i < n && (isJSIdentCont(src[i]) || src[i] == '.') {
				if (src[i] == 'e' || src[i] == 'E') && i+1 < n && (src[i+1] == '+' || src[i+1] == '-') {
					i += 2
					continue
				}
				i++
			}
			flushWS(b, true)
			out = append(out, src[start:i]...)
			lastOutByte = out[len(out)-1]
			hasLastOut = true
			canRegex = false
			lastIncDec = false
			continue
		}

		// Handle template interpolation braces
		if len(tmplStack) > 0 {
			if b == '{' {
				tmplStack[len(tmplStack)-1]++
			} else if b == '}' {
				tmplStack[len(tmplStack)-1]--
				if tmplStack[len(tmplStack)-1] == 0 {
					tmplStack = tmplStack[:len(tmplStack)-1]
					flushWS('}', false)
					emitByte('}')
					i = scanTemplateText(i + 1)
					continue
				}
			}
		}

		// Multi-char ++ / -- check for ASI + canRegex
		if (b == '+' || b == '-') && i+1 < n && src[i+1] == b {
			flushWS(b, false)
			emitByte(b)
			emitByte(b)
			i += 2
			canRegex = false
			lastIncDec = true
			continue
		}

		flushWS(b, false)
		emitByte(b)
		i++
		lastIncDec = false
		switch b {
		case ')', ']':
			canRegex = false
		default:
			canRegex = true
		}
	}

	return bytes.TrimSpace(out)
}

func servePrecompressedEmbeddedJS(w http.ResponseWriter, r *http.Request, hash string, plain, gz []byte) {
	setSandboxCORS(w)
	setHeaderIfEmpty(w.Header(), "X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	if r.URL.Query().Get("v") == hash {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	servePrecompressedPayload(w, r, hash, plain, gz)
}

func servePrecompressedPayload(w http.ResponseWriter, r *http.Request, hash string, plain, gz []byte) {
	useGzip := len(gz) > 0 && acceptsEncoding(r, "gzip")
	addVaryHeader(w.Header(), "Accept-Encoding")
	etag := `"` + hash + `"`
	body := plain
	if useGzip {
		etag = `"` + hash + `-gzip"`
		body = gz
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.Header().Set("ETag", etag)
	if MatchesETag(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func isValidGzipTestHelper(data []byte) bool {
	return len(data) > 2 && data[0] == 0x1f && data[1] == 0x8b
}

var _ = strings.TrimSpace
