package core

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// MaximumInputBytes is the largest text that is parsed, or kept whole in history.
const MaximumInputBytes = 256 * 1024

// Fetch gets a URL for the network parsers; tests pass a stub to stay offline.
type Fetch func(ctx context.Context, url, accept string) ([]byte, error)

// input is one text to parse.
type input struct {
	Lang
	text string
	// previous is the text copied before this one, for the b64 and db64 keywords.
	previous string
	fetch    Fetch
}

type parser struct {
	info ParserInfo
	// slow marks network lookups and external commands. The engine runs them
	// concurrently after the others, so they never hold back known results.
	slow  bool
	parse func(ctx context.Context, in input) []Result
}

// local adapts a parser that needs neither a context nor more than one result.
func local(name string, fn func(in input) (parsed, details string, ok bool)) parser {
	return builtin(name, false, func(_ context.Context, in input) []Result {
		parsed, details, ok := fn(in)
		if !ok {
			return nil
		}
		return []Result{{Parser: name, Parsed: parsed, Details: details}}
	})
}

func builtin(name string, slow bool, fn func(ctx context.Context, in input) []Result) parser {
	info := catalog[name]
	info.Name = name
	return parser{info: info, slow: slow, parse: fn}
}

// Engine runs the parsers, in the order that decides the order of results: the
// first result is the overlay's main one, so specific parsers come first.
type Engine struct {
	parsers    []parser
	categories map[string]Category
	lang       Lang
	fetch      Fetch
	// Issues are problems in the custom parser config, for settings to show.
	Issues []string
}

// NewEngine makes an engine with the custom parsers of the config file, if
// there is one; an empty path loads none.
func NewEngine(lang Lang, customConfig string, fetch Fetch) *Engine {
	if fetch == nil {
		fetch = httpFetch
	}
	e := &Engine{lang: lang, fetch: fetch, categories: map[string]Category{}}
	e.parsers = append(e.parsers, generators...)
	if customConfig != "" {
		custom, issues := loadCustom(lang, customConfig)
		e.parsers = append(e.parsers, custom...)
		e.Issues = issues
	}
	e.parsers = append(e.parsers, recognizers...)
	for _, p := range e.parsers {
		if _, dup := e.categories[p.info.Name]; !dup {
			e.categories[p.info.Name] = p.info.Category
		}
	}
	// Older history entries label IP results "IPv4".
	e.categories["IPv4"] = Network
	return e
}

var recognizers = []parser{
	builtin("GitHub", true, parseGitHub),
	local(VideoDownload, parseVideo),
	local("JWT", parseJWT),
	builtin("PEM Certificate", false, parsePEM),
	local("SSH Public Key", parseSSHKey),
	local("MAC Address", parseMAC),
	local("CIDR", parseCIDR),
	local("UUID", parseUUID),
	local("ObjectID", parseObjectID),
	local("Hash", parseHash),
	local("IPv6", parseIPv6),
	builtin("IP", true, parseIP),
	local("Timestamp", parseTimestamp),
	local("HTTP Status", parseHTTPStatus),
	local("Number Base", parseNumberBase),
	local("Data Size", parseDataSize),
	local("Data Rate", parseDataRate),
	local("Cron", parseCron),
	local("URL", parseURL),
	local("JSON", parseJSON),
	local("JSON5", parseJSON5),
	local("XML", parseXML),
	local("TOML", parseTOML),
	local("YAML", parseYAML),
	local("HTML Entity", parseHTMLEntity),
	local("Unicode Escape", parseUnicodeEscape),
	local("Base64", parseBase64),
	builtin("DNS", true, parseDNS),
}

// Infos describes the parsers in order.
func (e *Engine) Infos() []ParserInfo {
	infos := make([]ParserInfo, len(e.parsers))
	for i, p := range e.parsers {
		infos[i] = p.info
	}
	return infos
}

// Category is the category of the parser that a result names.
func (e *Engine) Category(name string) Category {
	if c, ok := e.categories[name]; ok {
		return c
	}
	return Text
}

// Parse calls emit with the results of the local parsers, then again with the
// full list so far as each slow parser reports. The first call always happens,
// with no results when nothing matched. Calls never overlap, and Parse returns
// after the last one. enabled nil runs every parser.
func (e *Engine) Parse(ctx context.Context, content, previous string, enabled func(name string) bool, emit func([]Result)) {
	in := input{Lang: e.lang, text: strings.TrimSpace(content), fetch: e.fetch}
	if len(previous) <= MaximumInputBytes {
		in.previous = previous
	}
	if in.text == "" || len(content) > MaximumInputBytes {
		emit(nil)
		return
	}
	found := make([][]Result, len(e.parsers))
	var slow []int
	for i, p := range e.parsers {
		switch {
		case enabled != nil && !enabled(p.info.Name):
		case p.slow:
			slow = append(slow, i)
		default:
			found[i] = p.parse(ctx, in)
		}
	}
	emit(slices.Concat(found...))

	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, i := range slow {
		wg.Go(func() {
			results := e.parsers[i].parse(ctx, in)
			if len(results) == 0 {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			found[i] = results
			emit(slices.Concat(found...))
		})
	}
	wg.Wait()
}

func httpFetch(ctx context.Context, url, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := fetchClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

var fetchClient = &http.Client{Timeout: 5 * time.Second}
