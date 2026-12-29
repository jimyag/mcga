package core

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dlclark/regexp2"
)

type customParser struct {
	Name        string          `json:"name"`
	Kind        string          `json:"kind"`
	Description localized       `json:"description"`
	Examples    []customExample `json:"examples"`
	Match       *string         `json:"match"`
	Command     string          `json:"command"`
	Args        []string        `json:"args"`
	TimeoutMs   *int            `json:"timeoutMs"`
	Enabled     *bool           `json:"enabled"`
	pattern     *regexp2.Regexp
	executable  string
	timeout     time.Duration
}

type localized struct{ Zh, En string }

// UnmarshalJSON takes one text for both languages, or an object with one for each.
func (l *localized) UnmarshalJSON(data []byte) error {
	var text string
	if json.Unmarshal(data, &text) == nil {
		*l = localized{text, text}
		return nil
	}
	var both struct {
		Zh string `json:"zh"`
		En string `json:"en"`
	}
	if err := json.Unmarshal(data, &both); err != nil {
		return err
	}
	*l = localized(both)
	return nil
}

type customExample struct {
	Input    string    `json:"input"`
	Expected localized `json:"expected"`
}

// loadCustom reads the config's parsers, and the problems that keep one from loading or running.
func loadCustom(l Lang, path string) (parsers []parser, issues []string) {
	issue := func(zh, en string, args ...any) { issues = append(issues, fmt.Sprintf(l.Tr(zh, en), args...)) }
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var file struct {
		Parsers []*customParser `json:"parsers"`
	}
	if err == nil {
		err = json.Unmarshal(data, &file)
	}
	if err != nil {
		issue("配置无法解析：%v", "The config cannot be read: %v", err)
		return nil, issues
	}
	for i, c := range file.Parsers {
		if c == nil || c.Name == "" || c.Command == "" {
			issue("parsers[%d]：缺少 name 或 command", "parsers[%d]: name or command is missing", i)
			continue
		}
		if c.Enabled != nil && !*c.Enabled {
			continue
		}
		if c.Kind != "" && c.Kind != "command" {
			issue("%s：只支持 command，不支持 %s", "%s: only command is supported, not %s", c.Name, c.Kind)
			continue
		}
		if c.Match != nil {
			// regexp2 rather than regexp: configs written for the Swift and .NET apps may use lookarounds.
			c.pattern, err = regexp2.Compile(*c.Match, regexp2.None)
			if err != nil {
				issue("%s：match 不是有效的正则表达式", "%s: match is not a valid regular expression", c.Name)
				continue
			}
			c.pattern.MatchTimeout = time.Second
		}
		c.executable = expandHome(c.Command)
		if !isRunnable(c.executable) {
			// Still loaded: making the file executable fixes it without touching the config.
			issue("%s：命令不存在或不可执行：%s", "%s: the command is missing or not executable: %s", c.Name, c.executable)
		}
		ms := 500
		if c.TimeoutMs != nil {
			ms = min(max(*c.TimeoutMs, 50), 10_000)
		}
		c.timeout = time.Duration(ms) * time.Millisecond
		parsers = append(parsers, parser{info: c.info(), slow: true, parse: c.parse})
	}
	return parsers, issues
}

func (c *customParser) info() ParserInfo {
	info := ParserInfo{Name: c.Name, Category: Custom, Zh: c.Description.Zh, En: c.Description.En}
	if info.Zh == "" {
		info.Zh = "执行本地命令解析剪切板内容。"
	}
	if info.En == "" {
		info.En = "Runs a local command to parse clipboard content."
	}
	for _, e := range c.Examples {
		info.Examples = append(info.Examples, Example{Input: e.Input, Zh: e.Expected.Zh, En: e.Expected.En})
	}
	return info
}

func (c *customParser) parse(ctx context.Context, in input) []Result {
	if c.pattern != nil {
		if ok, err := c.pattern.MatchString(in.text); err != nil || !ok {
			return nil
		}
	}
	if !isRunnable(c.executable) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.executable, c.Args...)
	hideConsole(cmd)
	cmd.Stdin = strings.NewReader(in.text)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	// A child the command left behind may keep stdout open; do not wait for it.
	cmd.WaitDelay = 200 * time.Millisecond
	if cmd.Run() != nil || !utf8.Valid(stdout.Bytes()) {
		return nil
	}
	output := strings.TrimSpace(stdout.String())
	if output == "" {
		return nil
	}
	first, _, more := strings.Cut(output, "\n")
	r := Result{Parser: c.Name, Parsed: strings.TrimRight(first, "\r")}
	if more {
		r.Details = output
	}
	return []Result{r}
}

func expandHome(command string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return command
	}
	if command == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(command, "~/"); ok {
		command = filepath.Join(home, rest)
	}
	return strings.NewReplacer("${HOME}", home, "$HOME", home).Replace(command)
}

func isRunnable(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	_, err := exec.LookPath(path)
	return err == nil
}
