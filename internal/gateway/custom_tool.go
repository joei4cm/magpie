package gateway

import (
	"encoding/json"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/yetone/magpie/internal/lazyre"
)

// Codex offers custom tools on Responses (exec in code mode, apply_patch):
// a tool of type custom whose call carries free-form input. A vendor's
// Responses API may take none of them, or only some: DeepSeek's answers
// 400 "Unsupported custom tool: 'exec'. Only 'apply_patch' is supported."
// to a request that only offers exec (#2656). A relay sends the tools as
// they came, so such a request is translated instead, on the same API:
// the translation offers each custom tool as a function taking its input
// (customSchema) and gives a call to one back as the custom_tool_call
// Codex runs. Once the model has turned them away it is translated from
// the start.

// customToolRefusal is an upstream turning a custom tool away: DeepSeek's
// "Unsupported custom tool: 'exec'", or the type named unsupported — as
// xAI names it, Rust's own wording, "unknown variant `custom`" (#3392). A
// refusal of anything else about a tool doesn't match.
var customToolRefusal = lazyre.New(`(?i)unsupported custom tool|custom tools? (?:is |are )?not (?:supported|allowed)|(?:unsupported|unknown|invalid) tool type[^\n{}]{0,20}?['"\x60]custom['"\x60]|tool type ['"\x60]custom['"\x60] (?:is )?(?:not supported|unsupported)|unknown variant[^\n{}]{0,20}?['"\x60]custom['"\x60]`)

// customToolRefused is how unfit remembers model turning custom tools
// away.
func customToolRefused(model string) string { return "custom tools\x00" + model }

// hasCustomTool reports whether a Responses body offers a custom tool:
// among its tools, in a namespace there, or in an input item that carries
// tools (Responses Lite's additional_tools, a tool search's output).
func hasCustomTool(body []byte) bool {
	if !bodyHas(body, `"custom"`) {
		return false
	}
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return false
	}
	if customIn(m["tools"]) {
		return true
	}
	items, _ := m["input"].([]any)
	for _, it := range items {
		if im, _ := it.(map[string]any); im != nil && customIn(im["tools"]) {
			return true
		}
	}
	return false
}

// customIn reports whether a list of tools has a custom one, a namespace's
// included.
func customIn(v any) bool {
	tools, _ := v.([]any)
	for _, t := range tools {
		tm, _ := t.(map[string]any)
		if tm == nil {
			continue
		}
		if tm["type"] == "custom" || tm["type"] == "namespace" && customIn(tm["tools"]) {
			return true
		}
	}
	return false
}

// customStream gives a custom tool's input as its call's arguments come,
// a piece at a time: the text of the input string in {"input":"…"} (or of
// a lone JSON string), unescaped, as the custom_tool_call_input deltas a
// client reads while the model writes a patch. What can't be read yet (an
// escape or a character cut off) waits for the next piece. The finished
// item's input is customInput's of the whole arguments; arguments of
// another shape stream nothing.
//
// The input is read as the model meant it, not as strict JSON (#7753,
// saiswj): a model writing a regex or a Windows path puts \d, \., \U in
// the string and a raw tab or an unescaped " in it, and decoding with
// json.Unmarshal gave up at the first of them — the stream went quiet for
// the rest of the call. take keeps an escape JSON doesn't define and a
// control character as written, decodes the escapes JSON does, and ends
// the input at a " only when what follows it (after spaces) is , or } —
// or the arguments' end once finish reads them whole.
type customStream struct {
	pend  []byte // of the input string, read and not given yet
	depth int
	str   bool   // in a string that isn't the input
	esc   bool   // after its backslash
	key   []byte // the depth-1 key being read, raw
	inKey bool   // the string being read is that key
	want  bool   // a key is next, at depth 1
	last  string // the last depth-1 key
	value bool   // the depth-1 value next is the input's
	in    bool   // in the input string
	fin   bool   // the arguments are whole (finish): nothing is waited on
	over  bool   // the input is given, or there is none
}

// feed reads the next piece of the arguments and gives what it adds to
// the input.
func (c *customStream) feed(s string) string {
	if c.over {
		return ""
	}
	if c.in {
		c.pend = append(c.pend, s...)
		return c.take()
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch {
		case c.str:
			if c.inKey {
				c.key = append(c.key, b)
			}
			switch {
			case c.esc:
				c.esc = false
			case b == '\\':
				c.esc = true
			case b == '"':
				c.str = false
				if c.inKey {
					c.inKey = false
					c.last = ""
					json.Unmarshal(append([]byte{'"'}, c.key...), &c.last)
				}
			}
		case b == '"' && (c.depth == 0 || c.depth == 1 && c.value):
			c.in = true
			c.pend = append(c.pend, s[i+1:]...)
			return c.take()
		case b == '"':
			c.str = true
			if c.depth == 1 && c.want {
				c.inKey, c.key, c.want = true, c.key[:0], false
			}
		case b == '{' || b == '[':
			c.depth++
			if c.depth == 1 && b == '{' {
				c.want = true
			}
		case b == '}' || b == ']':
			if c.depth--; c.depth <= 0 {
				c.over = true
				return ""
			}
		case b == ':' && c.depth == 1:
			c.value = c.last == "input"
		case b == ',' && c.depth == 1:
			c.want, c.value = true, false
		case b == ' ' || b == '\t' || b == '\n' || b == '\r':
		case c.depth == 0:
			c.over = true // not JSON this reads
			return ""
		case c.depth == 1:
			c.value = false // the input isn't a string
		}
	}
	return ""
}

// finish gives what is left of the input once the arguments are whole:
// what take was holding for a next piece — a cut escape or character —
// is read as written, and a " spaces alone follow ends the string.
func (c *customStream) finish() string {
	c.fin = true
	return c.take()
}

// take unescapes what can be read of the input string so far, up to its
// closing quote.
func (c *customStream) take() string {
	n, end := 0, false
scan:
	for n < len(c.pend) {
		switch c.pend[n] {
		case '"':
			// ends the input only at the arguments' own closing: , a key's
			// " follows, or } the arguments end with, after spaces (a " in
			// the input stands before a ) too: q({search_query:"go
			// generics"}) — #7753). Any other " is the input's own. At the
			// cut either way waits for what follows it.
			i := n + 1
			for i < len(c.pend) && spaceByte(c.pend[i]) {
				i++
			}
			if i == len(c.pend) {
				if c.fin {
					end = true
				}
				break scan
			}
			j := i + 1
			for j < len(c.pend) && spaceByte(c.pend[j]) {
				j++
			}
			switch {
			case c.pend[i] == ',' && j < len(c.pend) && c.pend[j] == '"':
				end = true // ," a key after: the string closed
			case c.pend[i] == ',' && j == len(c.pend) && c.fin:
				end = true // the arguments ended on the ,
			case c.pend[i] == '}' && j == len(c.pend) && c.fin:
				end = true // } the arguments end with
			case j == len(c.pend) && (c.pend[i] == ',' || c.pend[i] == '}'):
				break scan // at the cut: wait whether the arguments end
			default:
				n++
			}
			if end {
				break scan
			}
		case '\\':
			if n+1 >= len(c.pend) {
				if c.fin {
					n++
					continue
				}
				break scan
			}
			if c.pend[n+1] != 'u' {
				n += 2 // read as JSON reads it, or kept as written
				continue
			}
			if n+6 > len(c.pend) {
				if c.fin {
					n += 2
					continue
				}
				break scan
			}
			hi := hex4(c.pend[n:])
			switch {
			case hi < 0:
				n += 2 // \u that isn't hex: kept as written
			case hi < 0xD800 || hi >= 0xDC00:
				n += 6 // no surrogate's first half: whole on its own
			default:
				// a pair's first half: the second must land in the same
				// piece it is given in, so it waits for a cut pair
				if n+12 > len(c.pend) {
					if c.fin {
						n += 6
						continue
					}
					break scan
				}
				if lo := hex4(c.pend[n+6:]); lo >= 0xDC00 && lo < 0xE000 {
					n += 12 // the pair whole
				} else {
					n += 6 // a lone half, read as JSON reads it
				}
			}
		default:
			n++
		}
	}
	// a character cut off waits too
	for k := 0; k < utf8.UTFMax-1 && n > 0 && !end && !utf8.Valid(c.pend[:n]); k++ {
		n--
	}
	text := unescapeJSONString(c.pend[:n])
	c.pend = c.pend[n:]
	if end {
		c.over, c.pend = true, nil
	}
	return text
}

// spaceByte is a byte JSON lets between tokens.
func spaceByte(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

// unescapeJSONString is the text of a JSON string's raw bytes, read as the
// model meant them rather than as json.Unmarshal reads them: the escapes
// JSON defines are decoded, and an escape it doesn't (\d, \., \U) and a
// control character are kept as written (#7753). A lone surrogate half is
// the replacement character, as Go decodes it.
func unescapeJSONString(raw []byte) string {
	var out []byte
	for i := 0; i < len(raw); {
		b := raw[i]
		if b != '\\' {
			out = append(out, b)
			i++
			continue
		}
		if i+1 >= len(raw) {
			out = append(out, b)
			break
		}
		switch e := raw[i+1]; e {
		case '"', '\\', '/':
			out = append(out, e)
			i += 2
		case 'b':
			out = append(out, '\b')
			i += 2
		case 'f':
			out = append(out, '\f')
			i += 2
		case 'n':
			out = append(out, '\n')
			i += 2
		case 'r':
			out = append(out, '\r')
			i += 2
		case 't':
			out = append(out, '\t')
			i += 2
		case 'u':
			rr := hex4(raw[i:])
			if rr < 0 {
				out = append(out, b, e)
				i += 2
				continue
			}
			i += 6
			if utf16.IsSurrogate(rr) {
				if dec := utf16.DecodeRune(rr, hex4(raw[i:])); dec != unicode.ReplacementChar {
					out = utf8.AppendRune(out, dec)
					i += 6
					continue
				}
				rr = unicode.ReplacementChar // a lone half, as Go decodes it
			}
			out = utf8.AppendRune(out, rr)
		default:
			out = append(out, b, e) // an escape JSON doesn't define, as written
			i += 2
		}
	}
	return string(out)
}
