package core

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var richTagTokenRegex = regexp.MustCompile(`(?i)</?(b|strong|i|em|u)>`)

// HasRichFormatting reports whether s contains supported inline rich-text tags (<b>, <i>, <u>).
func HasRichFormatting(s string) bool {
	return richTagTokenRegex.MatchString(s)
}

// StripRichFormatting removes supported inline formatting tags (<b>, <i>, <u>) for plain-text output.
func StripRichFormatting(s string) string {
	if s == "" {
		return ""
	}
	return richTagTokenRegex.ReplaceAllString(s, "")
}

func normalizeRichTag(tag string) (name string, closing bool) {
	lower := strings.ToLower(tag)
	closing = strings.HasPrefix(lower, "</")
	inner := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(lower, "</"), "<"), ">")
	switch inner {
	case "strong":
		inner = "b"
	case "em":
		inner = "i"
	}
	return inner, closing
}

// RichTextToHTMLBody converts text with <b>/<i>/<u> tags into safe HTML body markup.
func RichTextToHTMLBody(s string) string {
	matches := richTagTokenRegex.FindAllStringIndex(s, -1)
	if len(matches) == 0 {
		return strings.ReplaceAll(html.EscapeString(strings.ReplaceAll(s, "\r\n", "\n")), "\n", "<br>")
	}

	var out strings.Builder
	last := 0
	for _, m := range matches {
		if m[0] > last {
			chunk := html.EscapeString(strings.ReplaceAll(s[last:m[0]], "\r\n", "\n"))
			out.WriteString(strings.ReplaceAll(chunk, "\n", "<br>"))
		}
		name, closing := normalizeRichTag(s[m[0]:m[1]])
		if closing {
			out.WriteString("</" + name + ">")
		} else {
			out.WriteString("<" + name + ">")
		}
		last = m[1]
	}
	if last < len(s) {
		chunk := html.EscapeString(strings.ReplaceAll(s[last:], "\r\n", "\n"))
		out.WriteString(strings.ReplaceAll(chunk, "\n", "<br>"))
	}
	return out.String()
}

// RichTextToCFHTML wraps RichTextToHTMLBody in the Windows CF_HTML clipboard header format.
func RichTextToCFHTML(s string) string {
	fragment := RichTextToHTMLBody(s)
	const headerFmt = "Version:0.9\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
	prefix := "<html><body><!--StartFragment-->"
	suffix := "<!--EndFragment--></body></html>"

	dummyHeader := fmt.Sprintf(headerFmt, 0, 0, 0, 0)
	startHTML := len(dummyHeader)
	startFragment := startHTML + len(prefix)
	endFragment := startFragment + len(fragment)
	endHTML := endFragment + len(suffix)

	header := fmt.Sprintf(headerFmt, startHTML, endHTML, startFragment, endHTML-len(suffix))
	return header + prefix + fragment + suffix
}

func writeRTFEscapedText(out *strings.Builder, text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, r := range text {
		switch r {
		case '\\':
			out.WriteString(`\\`)
		case '{':
			out.WriteString(`\{`)
		case '}':
			out.WriteString(`\}`)
		case '\n':
			out.WriteString("\\par\r\n")
		case '\t':
			out.WriteString(`\tab `)
		default:
			if r >= 0x20 && r <= 0x7E {
				out.WriteRune(r)
			} else {
				// RTF Unicode escape: signed 16-bit integer followed by fallback '?'
				u := int16(r)
				out.WriteString(fmt.Sprintf(`\u%d?`, u))
			}
		}
	}
}

// RichTextToRTF converts text with <b>/<i>/<u> tags into a Windows Rich Text Format (CF_RTF) document.
func RichTextToRTF(s string) string {
	var out strings.Builder
	out.WriteString(`{\rtf1\ansi\ansicpg1251\deff0\uc1{\fonttbl{\f0\fswiss\fcharset204 Arial;}}\f0\fs22 `)

	matches := richTagTokenRegex.FindAllStringIndex(s, -1)
	last := 0
	for _, m := range matches {
		if m[0] > last {
			writeRTFEscapedText(&out, s[last:m[0]])
		}
		name, closing := normalizeRichTag(s[m[0]:m[1]])
		switch name {
		case "b":
			if closing {
				out.WriteString(`\b0 `)
			} else {
				out.WriteString(`\b `)
			}
		case "i":
			if closing {
				out.WriteString(`\i0 `)
			} else {
				out.WriteString(`\i `)
			}
		case "u":
			if closing {
				out.WriteString(`\ulnone `)
			} else {
				out.WriteString(`\ul `)
			}
		}
		last = m[1]
	}
	if last < len(s) {
		writeRTFEscapedText(&out, s[last:])
	}
	out.WriteString(`}`)
	return out.String()
}
