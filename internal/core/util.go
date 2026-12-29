package core

import (
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	utcLayout       = "2006-01-02 15:04:05.000 UTC"
	utcSecondLayout = "2006-01-02 15:04:05 UTC"
	isoLayout       = "2006-01-02T15:04:05.000Z"
)

func unixSeconds(seconds int64) time.Time { return time.Unix(seconds, 0).UTC() }

// decodeBase64 tries the standard alphabet, then the URL-safe one, then the same without padding.
func decodeBase64(value string) (data []byte, variant string, ok bool) {
	if data, err := base64.StdEncoding.DecodeString(value); err == nil {
		return data, "standard", true
	}
	value = strings.NewReplacer("-", "+", "_", "/").Replace(value)
	if data, err := base64.StdEncoding.DecodeString(value); err == nil {
		return data, "url-safe", true
	}
	if data, err := base64.RawStdEncoding.DecodeString(value); err == nil {
		return data, "url-safe-no-pad", true
	}
	return nil, "", false
}

func isPrintable(value string) bool {
	return value != "" && utf8.ValidString(value) && !strings.ContainsFunc(value, func(r rune) bool {
		return r < 32 && r != '\n' && r != '\r' && r != '\t'
	})
}

func isDigits(value string) bool {
	return value != "" && strings.Trim(value, "0123456789") == ""
}

// sectioned joins blocks of text with a blank line between them.
func sectioned(blocks ...string) string { return strings.Join(blocks, "\n\n") }

func joined(lines ...string) string { return strings.Join(lines, "\n") }
