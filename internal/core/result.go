// Package core recognizes clipboard text and turns it into readable results.
package core

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Lang is the language of results and of messages about the custom parser config.
type Lang string

const (
	Zh Lang = "zh"
	En Lang = "en"
)

// Tr picks the text for the language.
func (l Lang) Tr(zh, en string) string {
	if l == En {
		return en
	}
	return zh
}

// label writes "label：value" in Chinese and "label: value" in English; Layout reads both as a field.
func (l Lang) label(zh, en, value string) string {
	return l.Tr(zh+"："+value, en+": "+value)
}

// Result is what one parser made of the clipboard text.
type Result struct {
	Parser  string `json:"parserName"`
	Parsed  string `json:"parsed"`
	Details string `json:"details,omitempty"`
}

// Category groups parsers, in the order settings and filters list them.
type Category string

const (
	Custom     Category = "custom"
	Generator  Category = "generator"
	Identifier Category = "identifier"
	Network    Category = "network"
	Time       Category = "time"
	DataFormat Category = "dataFormat"
	Text       Category = "text"
)

// Categories lists every category in display order.
var Categories = []Category{Custom, Generator, Identifier, Network, Time, DataFormat, Text}

// ShowsFields reports whether results read as "label：value" facts; generated
// values, formatted data and decoded text stay verbatim.
func (c Category) ShowsFields() bool {
	return c == Custom || c == Identifier || c == Network || c == Time
}

// Content is the whole of a result, as copying and pasting take it. Custom
// commands keep only their first stdout line in Parsed and all of it in
// Details; data formats describe the input in Parsed and keep the formatted
// text in Details.
func (c Category) Content(r Result) string {
	if (c == Custom || c == DataFormat) && r.Details != "" {
		return r.Details
	}
	return r.Parsed
}

// Example shows in settings what a parser takes and gives.
type Example struct{ Input, Zh, En string }

// ParserInfo describes a parser to the user.
type ParserInfo struct {
	Name     string
	Category Category
	Zh, En   string
	Examples []Example
}

// Field is one "label：value" line of a result.
type Field struct{ Label, Value string }

// Layout splits a result into fields under an optional headline. ok is false
// when any line is not such a fact (formatted code, lists, sections), and the
// text then reads best verbatim.
func Layout(text string) (headline string, fields []Field, ok bool) {
	lines := slices.DeleteFunc(strings.Split(text, "\n"), func(l string) bool { return l == "" })
	for i, line := range lines {
		if f, isField := parseField(line); isField {
			fields = append(fields, f)
		} else if i == 0 {
			headline = strings.TrimSpace(line)
		} else {
			return "", nil, false
		}
	}
	return headline, fields, len(fields) > 0
}

func parseField(line string) (Field, bool) {
	if first, _ := utf8.DecodeRuneInString(line); unicode.IsSpace(first) {
		return Field{}, false
	}
	at, size := -1, 0
	for _, sep := range []string{"：", ": "} {
		if i := strings.Index(line, sep); i >= 0 && (at < 0 || i < at) {
			at, size = i, len(sep)
		}
	}
	if at < 0 {
		return Field{}, false
	}
	f := Field{Label: strings.TrimSpace(line[:at]), Value: strings.TrimSpace(line[at+size:])}
	if f.Label == "" || f.Value == "" || utf8.RuneCountInString(f.Label) > 16 || strings.ContainsAny(f.Label, "\"'{}[]<>") {
		return Field{}, false
	}
	return f, true
}
