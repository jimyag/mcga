package core

import (
	"encoding/json/jsontext"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var errJSON5 = errors.New("not JSON5")

// json5ToJSON rewrites JSON5 as strict JSON: comments, trailing commas,
// unquoted keys, single quotes and JavaScript numbers. It keeps the order of
// members, which decoding into a map would lose, and leaves checking the
// structure to the JSON parser that reads the output. NaN and Infinity have no
// JSON form and are errors.
func json5ToJSON(src string) (string, error) {
	var out strings.Builder
	comma := false // a comma held back until something other than a bracket follows
	for src != "" {
		r, size := utf8.DecodeRuneInString(src)
		switch {
		case unicode.IsSpace(r) || r == '\ufeff':
			src = src[size:]
			continue
		case strings.HasPrefix(src, "//"):
			if i := strings.IndexAny(src, "\n\r"); i >= 0 {
				src = src[i:]
			} else {
				src = ""
			}
			continue
		case strings.HasPrefix(src, "/*"):
			i := strings.Index(src[2:], "*/")
			if i < 0 {
				return "", errJSON5
			}
			src = src[i+4:]
			continue
		case r == ',':
			if comma {
				return "", errJSON5
			}
			comma, src = true, src[1:]
			continue
		}
		if comma {
			if r != ']' && r != '}' {
				out.WriteByte(',')
			} else if s := out.String(); s[len(s)-1] == '[' || s[len(s)-1] == '{' {
				return "", errJSON5 // [,] has no element before the comma
			}
			comma = false
		}
		switch {
		case strings.ContainsRune("{}[]:", r):
			out.WriteByte(src[0])
			src = src[1:]
		case r == '"' || r == '\'':
			value, rest, err := json5String(src)
			if err != nil {
				return "", err
			}
			quoted, err := jsontext.AppendQuote(nil, value)
			if err != nil {
				return "", err
			}
			out.Write(quoted)
			src = rest
		case r == '_' || r == '$' || unicode.IsLetter(r):
			end := strings.IndexFunc(src, func(r rune) bool {
				return r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
			})
			if end < 0 {
				end = len(src)
			}
			word := src[:end]
			src = src[end:]
			// After a colon or in an array a bare word is a value; elsewhere it is a key.
			if (word == "true" || word == "false" || word == "null") && !json5KeyFollows(src) {
				out.WriteString(word)
			} else if json5KeyFollows(src) {
				out.WriteString(strconv.Quote(word))
			} else {
				return "", errJSON5
			}
		default:
			end := strings.IndexFunc(src, func(r rune) bool {
				return !strings.ContainsRune("+-.", r) && !unicode.IsLetter(r) && !unicode.IsDigit(r)
			})
			if end <= 0 {
				return "", errJSON5
			}
			number, err := json5Number(src[:end])
			if err != nil {
				return "", err
			}
			out.WriteString(number)
			src = src[end:]
		}
	}
	return out.String(), nil
}

func json5KeyFollows(rest string) bool {
	for {
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, "/*") {
			return strings.HasPrefix(rest, ":")
		}
		_, after, ok := strings.Cut(rest[2:], "*/")
		if !ok {
			return false
		}
		rest = after
	}
}

func json5Number(text string) (string, error) {
	sign := ""
	if text[0] == '-' || text[0] == '+' {
		sign = strings.TrimPrefix(text[:1], "+")
		text = text[1:]
	}
	if len(text) > 2 && (text[:2] == "0x" || text[:2] == "0X") {
		n, ok := new(big.Int).SetString(text[2:], 16)
		if !ok || n.Sign() < 0 {
			return "", errJSON5
		}
		return sign + n.String(), nil
	}
	mantissa, exponent := text, ""
	if i := strings.IndexAny(text, "eE"); i >= 0 {
		mantissa, exponent = text[:i], text[i:]
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	if whole == "" && fraction == "" {
		return "", errJSON5
	}
	if whole == "" {
		whole = "0"
	}
	if fraction != "" {
		fraction = "." + fraction
	}
	number := sign + whole + fraction + exponent
	if !jsontext.Value(number).IsValid() {
		return "", errJSON5
	}
	return number, nil
}

func json5String(src string) (value, rest string, err error) {
	quote := src[0]
	var b strings.Builder
	for i := 1; i < len(src); i++ {
		switch c := src[i]; {
		case c == quote:
			return b.String(), src[i+1:], nil
		case c == '\n' || c == '\r':
			return "", "", errJSON5
		case c != '\\':
			b.WriteByte(c)
		default:
			i++
			if i == len(src) {
				return "", "", errJSON5
			}
			switch e := src[i]; e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'v':
				b.WriteByte('\v')
			case '0':
				b.WriteByte(0)
			case '\r': // a line continuation, which may be CRLF
				if strings.HasPrefix(src[i:], "\r\n") {
					i++
				}
			case '\n':
			case 'x':
				if i+2 >= len(src) {
					return "", "", errJSON5
				}
				v, err := strconv.ParseUint(src[i+1:i+3], 16, 8)
				if err != nil {
					return "", "", errJSON5
				}
				b.WriteRune(rune(v))
				i += 2
			case 'u':
				escape := unicodeEscapePattern.FindString(src[i-1:])
				if !strings.HasPrefix(src[i-1:], escape) || escape == "" {
					return "", "", errJSON5
				}
				var decoded string
				if jsontext.Value(`"` + escape + `"`).IsValid() {
					unquoted, err := jsontext.AppendUnquote(nil, `"`+escape+`"`)
					if err != nil {
						return "", "", errJSON5
					}
					decoded = string(unquoted)
				} else {
					return "", "", errJSON5
				}
				b.WriteString(decoded)
				i += len(escape) - 2
			default:
				b.WriteByte(e)
			}
		}
	}
	return "", "", errJSON5
}
