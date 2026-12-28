package core

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// VideoDownload names the parser whose results offer a download.
const VideoDownload = "Video Download"

func parseCIDR(in input) (string, string, bool) {
	prefix, err := netip.ParsePrefix(in.text)
	if err != nil || !prefix.Addr().Is4() {
		return "", "", false
	}
	if prefix.Bits() == 0 {
		return in.Tr("默认路由（所有地址）", "Default route (all addresses)"), "", true
	}
	first := prefix.Masked().Addr()
	size := uint64(1) << (32 - prefix.Bits())
	at := func(offset uint64) netip.Addr {
		b := first.As4()
		v := uint64(b[0])<<24 | uint64(b[1])<<16 | uint64(b[2])<<8 | uint64(b[3])
		v += offset
		return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
	}
	var lines []string
	if prefix.Addr() != first {
		lines = append(lines, fmt.Sprintf(in.Tr("输入：%s → 网络：%s", "Input: %s → network: %s"), prefix, prefix.Masked()))
	}
	switch prefix.Bits() {
	case 32:
		lines = append(lines, in.label("单主机地址", "Single host", first.String()))
	case 31:
		lines = append(lines, in.Tr("点对点链路（RFC 3021）", "Point-to-point link (RFC 3021)"),
			in.label("可用范围", "Usable range", fmt.Sprintf("%s - %s (2)", first, at(1))))
	default:
		lines = append(lines,
			in.label("网络地址", "Network", first.String()),
			in.label("广播地址", "Broadcast", at(size-1).String()),
			in.label("可用范围", "Usable range", fmt.Sprintf("%s - %s (%d)", at(1), at(size-2), size-2)))
	}
	return joined(lines...), "", true
}

func parseIPv6(in input) (string, string, bool) {
	addr, err := netip.ParseAddr(strings.Trim(in.text, "[]"))
	if err != nil || !addr.Is6() || addr.Zone() != "" {
		return "", "", false
	}
	kind := in.label("类型", "Type", ipv6Kind(in.Lang, addr))
	return kind, joined(
		in.label("压缩", "Compressed", addr.String()),
		in.label("展开", "Expanded", addr.StringExpanded()),
		kind,
	), true
}

func ipv6Kind(l Lang, a netip.Addr) string {
	switch {
	case a.IsLoopback():
		return l.Tr("回环地址 (::1)", "Loopback (::1)")
	case a.IsUnspecified():
		return l.Tr("未指定地址 (::)", "Unspecified (::)")
	case a.Is4In6():
		return l.Tr("IPv4 映射地址 (::ffff:0:0/96)", "IPv4-mapped (::ffff:0:0/96)")
	case a.IsLinkLocalUnicast():
		return l.Tr("链路本地地址 (fe80::/10)", "Link-local (fe80::/10)")
	case a.IsPrivate():
		return l.Tr("唯一本地地址 (fc00::/7)", "Unique local (fc00::/7)")
	case a.IsMulticast():
		return l.Tr("多播地址 (ff00::/8)", "Multicast (ff00::/8)")
	}
	return l.Tr("全局单播地址", "Global unicast")
}

var sharedAddressSpace = netip.MustParsePrefix("100.64.0.0/10")

func isPublicIPv4(a netip.Addr) bool {
	b := a.As4()
	return b[0] != 0 && b[0] < 224 && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !sharedAddressSpace.Contains(a)
}

func parseIP(ctx context.Context, in input) []Result {
	addr, err := netip.ParseAddr(in.text)
	if err != nil || !addr.Is4() || !isPublicIPv4(addr) {
		return nil
	}
	b := addr.As4()
	parsed := in.Tr("公网 IP", "Public IP")
	details := joined(
		in.label("八位组", "Octets", addr.String()),
		in.label("二进制", "Binary", fmt.Sprintf("%08b.%08b.%08b.%08b", b[0], b[1], b[2], b[3])),
	)
	if geo := geolocate(ctx, in, addr); geo != "" {
		parsed = geo
		details = sectioned(details, joined(in.Tr("地理位置信息：", "Geolocation:"), geo))
	}
	return []Result{{Parser: "IP", Parsed: parsed, Details: details}}
}

// geolocate returns the known facts about an address, or nothing when the lookup fails.
func geolocate(ctx context.Context, in input, addr netip.Addr) string {
	// ip-api.com serves its free endpoint over plain HTTP only.
	data, err := in.fetch(ctx, fmt.Sprintf("http://ip-api.com/json/%s?fields=status,message,country,regionName,city,isp,reverse,query&lang=%s",
		addr, in.Tr("zh-CN", "en")), "")
	if err != nil {
		return ""
	}
	var geo struct {
		Status     string `json:"status"`
		Country    string `json:"country"`
		RegionName string `json:"regionName"`
		City       string `json:"city"`
		ISP        string `json:"isp"`
		Reverse    string `json:"reverse"`
	}
	if json.Unmarshal(data, &geo) != nil || geo.Status != "success" {
		return ""
	}
	var lines []string
	for _, f := range [][3]string{
		{"国家", "Country", geo.Country}, {"地区", "Region", geo.RegionName}, {"城市", "City", geo.City},
		{"ISP", "ISP", geo.ISP}, {"反向 DNS", "Reverse DNS", geo.Reverse},
	} {
		if f[2] != "" {
			lines = append(lines, in.label(f[0], f[1], f[2]))
		}
	}
	return joined(lines...)
}

var domainPattern = regexp.MustCompile(`(?i)^([a-z0-9]([a-z0-9\-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func parseDNS(ctx context.Context, in input) []Result {
	if !domainPattern.MatchString(in.text) {
		return nil
	}
	providers := [...]struct{ name, url string }{
		{"Cloudflare DoH", "https://cloudflare-dns.com/dns-query"},
		{"Google DoH", "https://dns.google/resolve"},
		{"AliDNS DoH", "https://dns.alidns.com/dns-query"},
	}
	records := [...]struct {
		number int
		name   string
	}{{1, "A"}, {28, "AAAA"}, {5, "CNAME"}}

	// All queries at once; the results keep the provider and record type order.
	results := make([]*Result, len(providers)*len(records))
	var wg sync.WaitGroup
	for p, provider := range providers {
		for r, record := range records {
			wg.Go(func() {
				query := url.Values{"name": {in.text}, "type": {fmt.Sprint(record.number)}}
				data, err := in.fetch(ctx, provider.url+"?"+query.Encode(), "application/dns-json")
				if err != nil {
					return
				}
				var response struct {
					Status int
					Answer []struct {
						Type int    `json:"type"`
						Data string `json:"data"`
					}
				}
				if json.Unmarshal(data, &response) != nil || response.Status != 0 {
					return
				}
				lines := []string{fmt.Sprintf("DNS/%s via %s", record.name, provider.name)}
				for _, a := range response.Answer {
					if a.Type == record.number {
						lines = append(lines, a.Data)
					}
				}
				if len(lines) > 1 {
					results[p*len(records)+r] = &Result{Parser: "DNS", Parsed: joined(lines...)}
				}
			})
		}
	}
	wg.Wait()
	var found []Result
	for _, r := range results {
		if r != nil {
			found = append(found, *r)
		}
	}
	return found
}

func parseURL(in input) (string, string, bool) {
	if len(in.text) > 8192 || !strings.Contains(in.text, "://") {
		return "", "", false
	}
	u, err := url.Parse(in.text)
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return "", "", false
	}
	lines := []string{"Scheme: " + u.Scheme, "Host: " + u.Hostname()}
	for _, f := range [][2]string{{"Port", u.Port()}, {"Path", u.Path}, {"Fragment", u.Fragment}} {
		if f[1] != "" {
			lines = append(lines, f[0]+": "+f[1])
		}
	}
	if u.RawQuery != "" {
		lines = append(lines, "", "Query:")
		for pair := range strings.SplitSeq(u.RawQuery, "&") {
			name, value, _ := strings.Cut(pair, "=")
			lines = append(lines, fmt.Sprintf("  %s = %s", unescape(name), unescape(value)))
		}
	}
	text := joined(lines...)
	details := text
	if decoded := unescape(in.text); decoded != in.text {
		details = sectioned(text, joined("Decoded:", decoded))
	}
	return text, details, true
}

// unescape decodes percent escapes, keeping text that is not properly escaped.
func unescape(s string) string {
	decoded, err := url.PathUnescape(s)
	if err != nil {
		return s
	}
	return decoded
}

func parseMAC(in input) (string, string, bool) {
	separated := macPattern.MatchString(in.text)
	// Twelve bare digits are more likely a number than an address.
	if !separated && (len(in.text) != 12 || !hexPattern.MatchString(in.text) || isDigits(in.text)) {
		return "", "", false
	}
	digits := strings.ToLower(strings.NewReplacer(":", "", "-", "", ".", "").Replace(in.text))
	var parts []string
	for b := range slices.Chunk([]byte(digits), 2) {
		parts = append(parts, string(b))
	}
	var first byte
	fmt.Sscanf(parts[0], "%x", &first)
	kind := in.Tr("单播", "Unicast")
	if digits == "ffffffffffff" {
		kind = in.Tr("广播", "Broadcast")
	} else if first&1 != 0 {
		kind = in.Tr("组播", "Multicast")
	}
	scope := in.Tr("全局管理", "Universally administered")
	if first&2 != 0 {
		scope = in.Tr("本地管理", "Locally administered")
	}
	return joined(
		"MAC: "+strings.Join(parts, ":"), "MAC (-): "+strings.Join(parts, "-"),
		in.label("类型", "Type", kind), in.label("管理方式", "Administration", scope),
		"OUI: "+strings.Join(parts[:3], ":"),
	), "", true
}

var macPattern = regexp.MustCompile(`^(?:[0-9a-fA-F]{2}(?::[0-9a-fA-F]{2}){5}|[0-9a-fA-F]{2}(?:-[0-9a-fA-F]{2}){5}|[0-9a-fA-F]{4}(?:\.[0-9a-fA-F]{4}){2})$`)

// VideoTarget is a link that may hold a video.
type VideoTarget struct{ URL, Host, platformZh, platformEn string }

// Platform is the site's name.
func (t VideoTarget) Platform(l Lang) string {
	return l.Tr(t.platformZh, cmp.Or(t.platformEn, t.platformZh))
}

var linkPattern = regexp.MustCompile(`https?://[^\s<>"\\]+`)

// FindVideo finds the one video link in a link or in text shared from an app.
func FindVideo(content string) (VideoTarget, bool) {
	links := linkPattern.FindAllString(content, 2)
	if len(links) != 1 {
		return VideoTarget{}, false
	}
	link := strings.Trim(links[0], ".,;，。；!！)）]】")
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path == "" || u.Path == "/" {
		return VideoTarget{}, false
	}
	host := strings.ToLower(u.Hostname())
	on := func(domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) }
	under := func(prefixes ...string) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(u.Path, p) })
	}
	t := VideoTarget{URL: link, Host: host}
	switch {
	case (on("x.com") || on("twitter.com")) && strings.Contains(u.Path, "/status/"):
		t.platformZh = "X / Twitter"
	case on("b23.tv") || on("bilibili.com") && under("/video/"):
		t.platformZh, t.platformEn = "哔哩哔哩", "Bilibili"
	case host == "v.douyin.com" || on("douyin.com") && under("/video/"):
		t.platformZh, t.platformEn = "抖音", "Douyin"
	case host == "vm.tiktok.com" || host == "vt.tiktok.com" || on("tiktok.com") && strings.Contains(u.Path, "/video/"):
		t.platformZh = "TikTok"
	case on("youtu.be") || on("youtube.com") && under("/watch", "/shorts/"):
		t.platformZh = "YouTube"
	case on("vimeo.com"):
		t.platformZh = "Vimeo"
	case slices.Contains([]string{".mp4", ".webm", ".mov", ".mkv", ".m3u8"}, strings.ToLower(path.Ext(u.Path))):
		t.platformZh, t.platformEn = "视频直链", "Direct video"
	default:
		return VideoTarget{}, false
	}
	return t, true
}

func parseVideo(in input) (string, string, bool) {
	t, ok := FindVideo(in.text)
	if !ok {
		return "", "", false
	}
	return joined(
		in.label("平台", "Platform", t.Platform(in.Lang)),
		in.label("画质", "Quality", in.Tr("最高可用画质", "Highest available")),
		in.label("保存目录", "Save to", "~/Downloads"),
	), "", true
}
