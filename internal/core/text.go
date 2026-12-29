package core

import (
	"encoding/json/jsontext"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

func byteSize(in input) string {
	return fmt.Sprintf(in.Tr("大小：%d 字节", "Size: %d bytes"), len(in.text))
}

func kindAndSize(in input, kind string) string {
	return in.label("类型", "Type", kind) + "  " + byteSize(in)
}

func isJSONContainer(text string) bool {
	return strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[")
}

func jsonKind(text string) string {
	if strings.HasPrefix(text, "{") {
		return "object"
	}
	return "array"
}

func parseJSON(in input) (string, string, bool) {
	if !isJSONContainer(in.text) {
		return "", "", false
	}
	formatted, ok := indentJSON([]byte(in.text))
	return kindAndSize(in, jsonKind(in.text)), formatted, ok
}

func parseJSON5(in input) (string, string, bool) {
	// Strict JSON already has a JSON result.
	if !isJSONContainer(in.text) || jsontext.Value(in.text).IsValid(jsontext.AllowDuplicateNames(true)) {
		return "", "", false
	}
	strict, err := json5ToJSON(in.text)
	if err != nil {
		return "", "", false
	}
	formatted, ok := indentJSON([]byte(strict))
	return kindAndSize(in, jsonKind(in.text)), formatted, ok
}

func parseYAML(in input) (string, string, bool) {
	if len(in.text) > 64*1024 || isJSONContainer(in.text) || !looksLikeYAML(in.text) {
		return "", "", false
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(in.text), &doc) != nil || len(doc.Content) != 1 {
		return "", "", false
	}
	var kind string
	switch doc.Content[0].Kind {
	case yaml.MappingNode:
		kind = "map"
	case yaml.SequenceNode:
		kind = "sequence"
	default:
		return "", "", false
	}
	var out strings.Builder
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if enc.Encode(&doc) != nil || enc.Close() != nil {
		return "", "", false
	}
	return kindAndSize(in, kind), strings.TrimSpace(out.String()), true
}

// looksLikeYAML wants two key, section or list lines, or a leading "---": one
// "key: value" line is usually prose or a log message.
func looksLikeYAML(text string) bool {
	if strings.HasPrefix(text, "---") {
		return true
	}
	structural := 0
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "- ") || strings.Contains(line, ": ") || strings.HasSuffix(line, ":") {
			structural++
		}
	}
	return structural >= 2
}

var tomlAssignment = regexp.MustCompile(`^[A-Za-z0-9_.-]+\s*=\s*.+`)

func parseTOML(in input) (string, string, bool) {
	if len(in.text) > 64*1024 || isJSONContainer(in.text) {
		return "", "", false
	}
	// One "a = b" line is usually code, so a snippet needs a key plus another key or a table.
	assignments, tables := 0, 0
	lines := strings.Split(in.text, "\n")
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		code, _, _ := strings.Cut(line, "#")
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			tables++
		} else if tomlAssignment.MatchString(code) {
			assignments++
		}
		if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			lines[i] = strings.TrimSpace(key) + " = " + strings.TrimSpace(value)
		}
	}
	if assignments == 0 || assignments+tables < 2 {
		return "", "", false
	}
	return "TOML  " + byteSize(in), strings.TrimSpace(joined(lines...)), true
}

func parseXML(in input) (string, string, bool) {
	if len(in.text) > 128*1024 || !strings.HasPrefix(in.text, "<") || !strings.HasSuffix(in.text, ">") {
		return "", "", false
	}
	root, formatted, err := indentXML(in.text)
	if err != nil {
		return "", "", false
	}
	return joined("Root: "+root, byteSize(in)), formatted, true
}

// indentXML puts each element on its own line, except inside one that holds
// text, whose spacing is content. The source of each tag stays as written.
func indentXML(text string) (root, formatted string, err error) {
	type node struct {
		source   string // the tag, text, comment or directive as written
		closing  string
		text     bool
		children []*node
	}
	doc := &node{}
	stack := []*node{doc}
	dec := xml.NewDecoder(strings.NewReader(text))
	// The clipboard holds decoded text, whatever encoding its declaration names.
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		start := dec.InputOffset()
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "", err
		}
		n := &node{source: text[start:dec.InputOffset()]}
		top := stack[len(stack)-1]
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) == 1 {
				if root != "" {
					return "", "", errors.New("more than one root element")
				}
				root = t.Name.Local
			}
			top.children = append(top.children, n)
			stack = append(stack, n)
		case xml.EndElement:
			top.closing = n.source // empty for a self-closing tag
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if strings.TrimSpace(n.source) == "" {
				continue
			}
			if len(stack) == 1 {
				return "", "", errors.New("text outside the root element")
			}
			n.text = true
			top.children = append(top.children, n)
		default:
			top.children = append(top.children, n)
		}
	}
	if root == "" {
		return "", "", errors.New("no root element")
	}

	var out strings.Builder
	var write func(n *node, depth int, inline bool)
	write = func(n *node, depth int, inline bool) {
		if !inline {
			out.WriteString(strings.Repeat("  ", depth))
		}
		out.WriteString(n.source)
		mixed := inline || slices.ContainsFunc(n.children, func(c *node) bool { return c.text })
		for _, c := range n.children {
			if !mixed {
				out.WriteByte('\n')
			}
			write(c, depth+1, mixed)
		}
		if !mixed && len(n.children) > 0 {
			out.WriteString("\n" + strings.Repeat("  ", depth))
		}
		out.WriteString(n.closing)
	}
	for i, n := range doc.children {
		if i > 0 {
			out.WriteByte('\n')
		}
		write(n, 0, false)
	}
	return root, out.String(), nil
}

// lengths describes a decoder's work, which only changes the text.
func lengths(in input, decoded string) string {
	return joined(
		in.label("原始长度", "Original length", strconv.Itoa(utf8.RuneCountInString(in.text))),
		in.label("解码长度", "Decoded length", strconv.Itoa(utf8.RuneCountInString(decoded))),
	)
}

var entityPattern = regexp.MustCompile(`&(?:#\d+|#x[0-9a-fA-F]+|[a-zA-Z][a-zA-Z0-9]+);`)

func parseHTMLEntity(in input) (string, string, bool) {
	// Only whole entities: html.UnescapeString alone would also take "&copy" out of a URL's query.
	decoded := entityPattern.ReplaceAllStringFunc(in.text, html.UnescapeString)
	return decoded, lengths(in, decoded), decoded != in.text
}

var unicodeEscapePattern = regexp.MustCompile(`(?:\\u[dD][89abAB][0-9a-fA-F]{2}\\u[dD][c-fC-F][0-9a-fA-F]{2})|\\u\{[0-9a-fA-F]{1,6}\}|\\u[0-9a-fA-F]{4}`)

func parseUnicodeEscape(in input) (string, string, bool) {
	if len(in.text) > 64*1024 {
		return "", "", false
	}
	decoded := unicodeEscapePattern.ReplaceAllStringFunc(in.text, func(escape string) string {
		var r rune
		if len(escape) == 12 {
			high, _ := strconv.ParseUint(escape[2:6], 16, 32)
			low, _ := strconv.ParseUint(escape[8:], 16, 32)
			r = utf16.DecodeRune(rune(high), rune(low))
		} else {
			v, _ := strconv.ParseUint(strings.Trim(escape[2:], "{}"), 16, 32)
			r = rune(v)
		}
		if !utf8.ValidRune(r) {
			return escape
		}
		return string(r)
	})
	return decoded, lengths(in, decoded), decoded != in.text
}

func parseBase64(in input) (string, string, bool) {
	if len(in.text) < 8 || strings.ContainsFunc(in.text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("+/-_=", r)
	}) {
		return "", "", false
	}
	data, variant, ok := decodeBase64(in.text)
	if !ok || !isPrintable(string(data)) {
		return "", "", false
	}
	return string(data), fmt.Sprintf(in.Tr("格式：%s  编码长度：%d  解码长度：%d 字节", "Format: %s  Encoded: %d  Decoded: %d bytes"),
		variant, len(in.text), len(data)), true
}
