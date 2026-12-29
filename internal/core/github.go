package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Validate path components before passing them to gh. Never send query strings or fragments.
var githubPath = regexp.MustCompile(`(?i)^/([a-z0-9][a-z0-9-]{0,38})/([a-z0-9_.-]{1,100})(?:/(pull|issues)/0*([1-9][0-9]{0,18})(?:/.*)?|/?)$`)

type githubRef struct{ repo, kind, number string }

var githubURL = regexp.MustCompile(`(?i)https?://github\.com/[^\s<>"\\，；。！？、）】]+`)

func githubLink(link string) (githubRef, bool) {
	u, err := url.Parse(link)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || !strings.EqualFold(u.Host, "github.com") {
		return githubRef{}, false
	}
	m := githubPath.FindStringSubmatch(u.EscapedPath())
	if m == nil || m[2] == "." || m[2] == ".." || strings.HasSuffix(m[1], "-") {
		return githubRef{}, false
	}
	owner := strings.ToLower(m[1])
	if slices.Contains([]string{"orgs", "users", "settings", "topics", "marketplace", "features", "collections", "search", "sponsors", "notifications", "login", "apps", "enterprise", "account", "organizations"}, owner) {
		return githubRef{}, false
	}
	return githubRef{m[1] + "/" + m[2], strings.ToLower(m[3]), m[4]}, true
}

// GitHubKey groups standalone links without merging surrounding messages.
func GitHubKey(text string) string {
	link := strings.TrimSpace(text)
	if len(link) < 4 || !strings.EqualFold(link[:4], "http") || githubURL.FindString(link) != link || strings.Count(link, "://") != 1 {
		return ""
	}
	ref, ok := githubLink(link)
	if !ok {
		return ""
	}
	return ref.key()
}

func (g githubRef) key() string { return strings.ToLower(g.repo) + "/" + g.kind + "/" + g.number }

func parseGitHub(ctx context.Context, in input) []Result {
	var refs []githubRef
	seen := make(map[string]bool)
	for _, link := range githubURL.FindAllString(in.text, -1) {
		ref, ok := githubLink(strings.TrimRight(link, ".,;!)]}'\x60"))
		if !ok || seen[ref.key()] {
			continue
		}
		seen[ref.key()] = true
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return nil
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		return []Result{{Parser: "GitHub", Parsed: in.Tr("未找到 GitHub CLI，请安装 gh。", "Install GitHub CLI (gh) to resolve links.")}}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out := make([]Result, len(refs))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	count := len(refs)
	for i := range refs {
		if ctx.Err() != nil {
			out[i] = Result{Parser: "GitHub", Parsed: fmt.Sprintf(in.Tr("还有 %d 个链接未完成查询", "%d more links could not be resolved"), len(refs)-i)}
			count = i + 1
			break
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			out[i] = refs[i].lookup(ctx, gh, in.Lang)
		})
	}
	wg.Wait()
	return out[:count]
}

func (g githubRef) lookup(ctx context.Context, gh string, l Lang) Result {
	endpoint := "repos/" + g.repo
	label := g.repo
	field := ".description"
	if g.number != "" {
		// GitHub's issues endpoint also returns pull requests.
		endpoint += "/issues/" + g.number
		label += " " + map[string]string{"pull": "PR", "issues": "Issue"}[g.kind] + " #" + g.number
		field = ".title"
	}
	cmd := exec.CommandContext(ctx, gh, "api", "--hostname", "github.com", endpoint, "--jq", field)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
	cmd.WaitDelay = time.Second
	hideConsole(cmd)
	data, err := cmd.Output()
	value := strings.TrimSpace(string(data))
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		value = l.Tr("查询超时", "Lookup timed out")
	case err != nil:
		value = l.Tr("查询失败，请检查 gh 登录状态和仓库权限", "Lookup failed. Check gh login and repository access.")
	case value == "":
		value = l.Tr("暂无项目简介", "No description")
	}
	return Result{Parser: "GitHub", Parsed: fmt.Sprintf("%s\n%s", label, value)}
}
