package core

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
)

// offline stands in for DoH and ip-api: every provider answers A queries only.
func offline(_ context.Context, url, _ string) ([]byte, error) {
	switch {
	case strings.Contains(url, "ip-api.com"):
		return []byte(`{"status":"success","country":"United States","city":"Mountain View","isp":"Google LLC"}`), nil
	case strings.HasSuffix(url, "type=1"):
		return []byte(`{"Status":0,"Answer":[{"type":1,"TTL":60,"data":"93.184.216.34"}]}`), nil
	}
	return []byte(`{"Status":0}`), nil
}

// parse returns the final results. The user's own custom parsers stay out.
func parse(e *Engine, content, previous string, only ...string) (results []Result) {
	var enabled func(string) bool
	if len(only) > 0 {
		enabled = func(name string) bool { return slices.Contains(only, name) }
	}
	e.Parse(context.Background(), content, previous, enabled, func(r []Result) { results = r })
	return results
}

func names(results []Result) []string {
	out := []string{}
	for _, r := range results {
		out = append(out, r.Parser)
	}
	return out
}

func TestGitHubLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test gh is a shell script")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	log := filepath.Join(dir, "calls")
	t.Setenv("GH_TEST_CALLS", log)
	script := `#!/bin/sh
test "$1 $2 $3" = "api --hostname github.com" || exit 2
echo "$4" >>"$GH_TEST_CALLS"
case "$4 $5 $6" in
 "repos/Org/Repo/issues/7 --jq .title") echo "Merge this";;
 "repos/Org/Repo/issues/8 --jq .title") echo "Bug";;
 "repos/Org/Repo --jq .description") echo "Project summary";;
 *) exit 3;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	e := NewEngine(En, "", offline)
	const root = "https://github.com/Org/Repo"
	input := "[review](" + root + "/pull/7/files?ref=private#diff) https://github.com/org/repo/pull/7/commits/123，" + root + "/issues/8?a=b；" + root + "/issues/8#comment " + root + "/ " + root
	want := []string{"Org/Repo PR #7\nMerge this", "Org/Repo Issue #8\nBug", "Org/Repo\nProject summary"}
	got := parse(e, input, "", "GitHub")
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i, r := range got {
		if r.Parsed != want[i] {
			t.Errorf("result %d: %q", i, r.Parsed)
		}
	}
	for _, bad := range []string{"https://github.com.evil.test/Org/Repo", "https://u@github.com/Org/Repo", root + "/pull/7oops", root + "/issues/-1", "https://github.com/u/%2e%2e", "https://github.com/settings/profile"} {
		if r := parse(e, bad, "", "GitHub"); len(r) != 0 {
			t.Errorf("unexpected result for %q: %v", bad, r)
		}
	}
	calls, err := os.ReadFile(log)
	if err != nil || len(strings.Fields(string(calls))) != 3 {
		t.Fatalf("calls: %s, %v", calls, err)
	}
	if got := parse(e, root+"/issues/9", "", "GitHub"); len(got) != 1 || !strings.Contains(got[0].Parsed, "Lookup failed") {
		t.Fatal(got)
	}
	t.Setenv("PATH", t.TempDir())
	if got := parse(e, root, "", "GitHub"); len(got) != 1 || !strings.Contains(got[0].Parsed, "Install GitHub CLI") {
		t.Fatal(got)
	}
	if got := parse(e, root, "", "none"); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestFirstResult(t *testing.T) {
	e := NewEngine(Zh, "", offline)
	for input, want := range map[string]string{
		"192.168.1.20/24":                       "CIDR",
		"550e8400-e29b-41d4-a716-446655440000":  "UUID",
		"507f1f77bcf86cd799439011":              "ObjectID",
		"d41d8cd98f00b204e9800998ecf8427e":      "Hash",
		"2001:db8::1":                           "IPv6",
		"8.8.8.8":                               "IP",
		"1700000000":                            "Timestamp",
		"404":                                   "HTTP Status",
		"0xff":                                  "Number Base",
		"*/5 * * * *":                           "Cron",
		"https://example.com/a/b?x=1&name=mcga": "URL",
		`{"hello":"world"}`:                     "JSON",
		`{hello: "world",}`:                     "JSON5",
		"<root><item>1</item></root>":           "XML",
		"name = \"mcga\"\ncount = 1":            "TOML",
		"title = \"mcga\"\n[server]":            "TOML",
		"hello: world\ncount: 1":                "YAML",
		"hello &amp; world":                     "HTML Entity",
		`\u4F60\u597D`:                          "Unicode Escape",
		"aGVsbG8gd29ybGQ=":                      "Base64",
		"example.com":                           "DNS",
		"{\n  // tsconfig\n  \"$schema\": \"https://json.schemastore.org/tsconfig\",\n  \"compilerOptions\": { \"strict\": true, },\n}": "JSON5",
		`{msg: 'it"s', note: "it's",}`: "JSON5",
	} {
		if got := names(parse(e, input, "")); len(got) == 0 || got[0] != want {
			t.Errorf("%q: got %v, want %s first", input, got, want)
		}
	}
	if got := parse(e, "404", "", "HTTP Status"); len(got) != 1 {
		t.Errorf("enabled filter: %v", got)
	}
	if got := parse(e, "404", "", "none"); len(got) != 0 {
		t.Errorf("disabled parsers ran: %v", got)
	}
}

func TestNotRecognized(t *testing.T) {
	e := NewEngine(Zh, "", offline)
	for _, c := range [][2]string{
		{"Error: file not found", "YAML"}, {"2024-01-01 12:00:00 ERROR: connection refused", "YAML"}, {"TODO: fix later", "YAML"},
		{"x = compute(1)", "TOML"}, {"138 - 1234 - 5678", "Cron"}, {`{"a":1}`, "JSON5"},
		{"{a:1,,b:2}", "JSON5"}, {"[,]", "JSON5"}, {"{a:NaN}", "JSON5"}, {"{a b:1}", "JSON5"}, {"[a]", "JSON5"},
		{"<a><b></a>", "XML"}, {"https://a.test/?a=1&copy=2", "HTML Entity"}, {`\uD83D`, "Unicode Escape"},
	} {
		if got := parse(e, c[0], "", c[1]); len(got) != 0 {
			t.Errorf("%s accepted %q: %v", c[1], c[0], got)
		}
	}
	for _, s := range []string{"5- 1 2 3 4", "-/5 1 2 3 4", "0x", "{", "[", "'", `{a:'\u`, `{a:'\x`, "{a:'\\"} {
		parse(e, s, "") // must not panic
	}
}

func TestVideoLinks(t *testing.T) {
	for input, host := range map[string]string{
		"https://x.com/demo/status/123":               "x.com",
		"https://www.bilibili.com/video/BV1xx411c7mD": "www.bilibili.com",
		"分享视频 https://v.douyin.com/example/ 复制后打开抖音":  "v.douyin.com",
		"https://www.tiktok.com/@demo/video/123":      "www.tiktok.com",
		"https://youtu.be/example":                    "youtu.be",
		"https://example.com/video.mp4?token=demo":    "example.com",
	} {
		if v, ok := FindVideo(input); !ok || v.Host != host {
			t.Errorf("%q: %v %v", input, v, ok)
		}
		if got := names(parse(NewEngine(Zh, "", offline), input, "")); got[0] != VideoDownload {
			t.Errorf("%q: video does not come before URL: %v", input, got)
		}
	}
	for _, input := range []string{"https://example.com/image.jpg", "https://x.com/demo", "https://x.com.evil.example/demo/status/123",
		"https://user:password@x.com/demo/status/123", "file:///tmp/video.mp4", "https://x.com/demo/status/1 https://x.com/demo/status/2"} {
		if v, ok := FindVideo(input); ok {
			t.Errorf("%q taken as a video: %v", input, v)
		}
	}
}

func TestResults(t *testing.T) {
	e := NewEngine(Zh, "", offline)
	for _, c := range []struct{ input, previous, parser, want string }{
		{"b64", "hello world", "Base64 Encode", "aGVsbG8gd29ybGQ="},
		{"db64", "aGVsbG8gd29ybGQ=", "Base64 Decode", "hello world"},
		{"aGVsbG8gd29ybGQ=", "", "Base64", "hello world"},
		{`hello \u4F60\u597D \u{1F600} \uD83D\uDE00`, "", "Unicode Escape", "hello 你好 😀 😀"},
		{"8.8.8.8", "", "IP", "国家：United States\n城市：Mountain View\nISP：Google LLC"},
		{"1-5 * * * *", "", "Cron", "每月，每天，每小时"},
		{"404", "", "HTTP Status", "404 Not Found\n类型：客户端错误"},
	} {
		if got := parse(e, c.input, c.previous, c.parser); len(got) != 1 || got[0].Parsed != c.want {
			t.Errorf("%s %q: got %+v, want %q", c.parser, c.input, got, c.want)
		}
	}
	for _, c := range []struct{ input, parser, want string }{
		{`{"url":"https://example.com/a","n":12345678901234567890}`, "JSON", "{\n  \"n\": 12345678901234567890,\n  \"url\": \"https://example.com/a\"\n}"},
		{"{b:.5,a:[+1,0x1F,-2.,],c:'\\x41\\u4F60\\\nz',/*x*/null:null}", "JSON5", "{\n  \"a\": [\n    1,\n    31,\n    -2\n  ],\n  \"b\": 0.5,\n  \"c\": \"A你z\",\n  \"null\": null\n}"},
		{"<?xml version=\"1.0\"?><a x='1'><b/><c>t <i>u</i></c></a>", "XML", "<?xml version=\"1.0\"?>\n<a x='1'>\n  <b/>\n  <c>t <i>u</i></c>\n</a>"},
		{"a:   1\nb:\n    - x", "YAML", "a: 1\nb:\n  - x"},
		{"a=1\n[t]", "TOML", "a = 1\n[t]"},
	} {
		if got := parse(e, c.input, "", c.parser); len(got) != 1 || got[0].Details != c.want {
			t.Errorf("%s %q: got %+v, want %q", c.parser, c.input, got, c.want)
		}
	}
	var dns []string
	for _, r := range parse(e, "example.com", "", "DNS") {
		dns = append(dns, r.Parsed)
	}
	if want := []string{"DNS/A via Cloudflare DoH\n93.184.216.34", "DNS/A via Google DoH\n93.184.216.34", "DNS/A via AliDNS DoH\n93.184.216.34"}; !slices.Equal(dns, want) {
		t.Errorf("DNS: %q", dns)
	}
	for name, want := range map[string]Category{"IP": Network, "IPv4": Network, "HTTP Status": Identifier, "JSON": DataFormat, "UUID Generator": Generator, "gone": Text} {
		if got := e.Category(name); got != want {
			t.Errorf("category of %s: %s", name, got)
		}
	}
}

func TestLayout(t *testing.T) {
	head, fields, ok := Layout("404 Not Found\n类型：客户端错误")
	if !ok || head != "404 Not Found" || !reflect.DeepEqual(fields, []Field{{"类型", "客户端错误"}}) {
		t.Error(head, fields, ok)
	}
	for _, s := range []string{"{\n  \"hello\": \"world\"\n}", "DNS/A via Cloudflare DoH\n104.20.23.154", "八位组：8.8.8.8\n\n地理位置信息：\n国家：美国"} {
		if _, fields, ok := Layout(s); ok {
			t.Errorf("%q read as fields %v", s, fields)
		}
	}
}

const (
	sshEd25519 = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBcK9AzGScEXMtbkjQLK8gojsSHuM7cismd8l5wEfrXX mcga-demo"
	sshRSA     = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQCZ8g6097RCqMirciRvz6kpVYJXoT4iwJzxqswUx+aTjqnEyBPr+8B9eXZq33DqDzWboZkOqyY16Wj4+z7dPJSPVIVmZv0oG6gOXccPzNicj115vs52ZA/4aon89/1rZqIF5s0lICkGHP59t1jLlrAm/LXWUkx97yZJ+EENtF8sRmPAFlO1VagdSUk1LJuZ79Fsbx0D/0wOnFyFjmdCy2ZJS6a8sgs2TOXIX8Dkcsuh047ERU1DGfDZmC49YHhOy9ZQYWgiZGWNJ5S8ABsZaxbMxUsQnIJ8oAzrZPOomCdlrm5tETvZ4HdJEqb578YL9h3vUnYYKtTWB8oerKkCNwHv"
	sshECDSA   = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBM390MBo0/G+xyU51GIBf5I9RclrR4YOT7/FpKjSqikkIBAzDg9EarwbpR+/yhFjAo27qc6e58yc8OuaS6s4pQ4= mcga-demo"
	certPEM    = `-----BEGIN CERTIFICATE-----
MIIC2jCCAcKgAwIBAgIJALGDDv1oGnueMA0GCSqGSIb3DQEBCwUAMBYxFDASBgNV
BAMMC2V4YW1wbGUuY29tMB4XDTI2MTAwNzA0MzkxN1oXDTM2MTAwNDA0MzkxN1ow
FjEUMBIGA1UEAwwLZXhhbXBsZS5jb20wggEiMA0GCSqGSIb3DQEBAQUAA4IBDwAw
ggEKAoIBAQCZ8g6097RCqMirciRvz6kpVYJXoT4iwJzxqswUx+aTjqnEyBPr+8B9
eXZq33DqDzWboZkOqyY16Wj4+z7dPJSPVIVmZv0oG6gOXccPzNicj115vs52ZA/4
aon89/1rZqIF5s0lICkGHP59t1jLlrAm/LXWUkx97yZJ+EENtF8sRmPAFlO1Vagd
SUk1LJuZ79Fsbx0D/0wOnFyFjmdCy2ZJS6a8sgs2TOXIX8Dkcsuh047ERU1DGfDZ
mC49YHhOy9ZQYWgiZGWNJ5S8ABsZaxbMxUsQnIJ8oAzrZPOomCdlrm5tETvZ4HdJ
Eqb578YL9h3vUnYYKtTWB8oerKkCNwHvAgMBAAGjKzApMCcGA1UdEQQgMB6CC2V4
YW1wbGUuY29tgg93d3cuZXhhbXBsZS5jb20wDQYJKoZIhvcNAQELBQADggEBAI0G
hcWfYZ6v0g8Y6nlXvNvfUfAkS31U8/rv8UIDzbzABWYZsktC3WbieNhdhrUBXctr
n23MsBZPAXq8T2e614qcg8L/SDZQIOUefuQghByMYDHJLsZFTvp+wpNTPEguy89R
1nduCNpR2oXAr1kIuvbIdwaVC9xjgJ7K4VZwvpT/q1227r88eDKYJIrhDP/5DsHr
PVzu2HEaUJ9tXDPkWGdMLeYtwJzM8Bsb6LKOrKrp8mJ8G0HtR67plLvrKPdbY8Vq
8i5/10xg8aeSqzTLRNG258zDxZvabBkj4Rm/qeg7Zskfll1w/3Ad1thph46XPjlr
H8evq1AgbNuygBS1I8I=
-----END CERTIFICATE-----`
)

func TestEnglishResults(t *testing.T) {
	e := NewEngine(En, "", offline)
	b64 := base64.RawURLEncoding.EncodeToString
	jwt := b64([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + b64([]byte(`{"sub":"demo","iat":1700000000,"exp":0}`)) + ".c2lnbmF0dXJl"
	for _, c := range []struct {
		parser, input string
		want          []string // none: rejected
	}{
		{"Data Size", "1048576", []string{"MiB: 1 MiB"}},
		{"Data Size", "1 MiB", []string{"B: 1048576 B"}},
		{"Data Size", "1 MB", []string{"B: 1000000 B"}},
		{"Data Size", "8 Mb", []string{"B: 1000000 B"}},
		{"Data Size", "1 Kib", []string{"B: 128 B"}},
		{"Data Size", "1 KB", []string{"B: 1000 B"}},
		{"Data Size", "0.5GiB", []string{"MiB: 512 MiB"}},
		{"Data Size", "1e6", []string{"MB: 1 MB"}},
		{"Data Size", "128Mi", []string{"B: 134217728 B"}},
		{"Data Size", "1G", []string{"B: 1000000000 B"}},
		{"Data Size", "0", []string{"B: 0 B"}},
		{"Data Size", "8位", []string{"B: 1 B"}},
		{"Data Size", "1024", []string{"Unitless number interpreted as bytes"}},
		{"Data Size", "1e20 B", []string{"B: 100000000000000000000 B"}},
		{"Data Rate", "100 Mbps", []string{"MB/s: 12.5 MB/s", "TB/s: 0.0000125 TB/s", "EiB/s: 0.0000000000108420217249 EiB/s"}},
		{"Data Rate", "1Gbps", []string{"MB/s: 125 MB/s"}},
		{"Data Rate", "1 MB/s", []string{"Mbit/s: 8 Mbit/s"}},
		{"Data Rate", "1 MiB/s", []string{"bit/s: 8388608 bit/s"}},
		{"Data Rate", "1 Kbps", []string{"B/s: 125 B/s"}},
		{"Data Rate", "8位/秒", []string{"B/s: 1 B/s"}},
		{"Data Rate", "8bps", []string{"B/s: 1 B/s"}},
		{"JWT", "Bearer " + jwt, []string{"Not verified (decode only)", "Expired (unverified claim)", "2023-11-14", `"sub": "demo"`}},
		{"JWT", "eyJhbGciOiJub25lIn0.eyJzdWIiOiJkZW1vIn0.", []string{"Algorithm: none"}},
		{"MAC Address", "02:11:22:33:44:55", []string{"MAC: 02:11:22:33:44:55", "Unicast", "Locally administered"}},
		{"MAC Address", "02-11-22-33-44-55", []string{"MAC: 02:11:22:33:44:55"}},
		{"MAC Address", "0211.2233.4455", []string{"MAC: 02:11:22:33:44:55"}},
		{"MAC Address", "ff:ff:ff:ff:ff:ff", []string{"Broadcast"}},
		{"MAC Address", "01:00:5e:00:00:01", []string{"Multicast"}},
		{"SSH Public Key", sshEd25519, []string{"Bits: 256", "SHA256:O1T2L5VsAh8RrTIDBxfzPiASqHK0gccsOjfFDynDRYw", "Comment: mcga-demo"}},
		{"SSH Public Key", sshRSA, []string{"Bits: 2048"}},
		{"SSH Public Key", sshECDSA, []string{"SHA256:+iOofQXxh6piIDE1ZKI2QZv4qYLKS2RbdfEdTazNArI"}},
		{"PEM Certificate", certPEM, []string{"example.com", "www.example.com", "Key bits: 2048", "2026-10-07 04:39:17 UTC", "2036-10-04 04:39:17 UTC",
			"d82c6cd5ee48019412157053a706f99253a03a99c1a7a58f7cf0c12eb3ba5561"}},
		{"CIDR", "192.168.1.20/24", []string{"Input: 192.168.1.20/24 → network: 192.168.1.0/24", "Network: ", "Broadcast: 192.168.1.255", "Usable range: 192.168.1.1 - 192.168.1.254 (254)"}},
	} {
		got := parse(e, c.input, "", c.parser)
		if len(got) != 1 {
			t.Errorf("%s %q: %v", c.parser, c.input, got)
			continue
		}
		for _, want := range c.want {
			if !strings.Contains(got[0].Parsed, want) {
				t.Errorf("%s %q: no %q in %q", c.parser, c.input, want, got[0].Parsed)
			}
		}
	}
	for parser, inputs := range map[string][]string{
		"Data Size":       {"100 Mbps", "8bps", "-1", "1e999", "1e-999", "NaN", "inf", "1mb", "1 MiB junk", "1 kg", "300ms", "1e308 EB"},
		"Data Rate":       {"100", "1/s", "1mbps", "-1Mbps", "1e999Mbps", "1MB/s junk"},
		"JWT":             {"abc.def.ghi", "e30.e30.c2ln", "eyJhbGciOiJIUzI1NiJ9.e30.", jwt + ".extra", "eyJhbGciOiJub25lIn0.W10."},
		"MAC Address":     {"00:11-22:33:44:55", "00:11:22:33:44", "001122334455", "gg:11:22:33:44:55"},
		"SSH Public Key":  {strings.Replace(sshEd25519, "ssh-ed25519 ", "ssh-rsa ", 1), "ssh-ed25519 AAAA////", "ssh-ed25519 Zm9v", sshEd25519 + "\nsecond line", "no-pty " + sshEd25519},
		"PEM Certificate": {"-----BEGIN CERTIFICATE-----\nZm9v\n-----END CERTIFICATE-----", certPEM + " junk", certPEM + "\njunk", strings.Replace(certPEM, "END CERTIFICATE", "END PRIVATE KEY", 1)},
	} {
		for _, input := range inputs {
			if got := parse(e, input, "", parser); len(got) != 0 {
				t.Errorf("%s accepted %q: %v", parser, input, got)
			}
		}
	}
	if got := parse(e, certPEM+"\n\n"+certPEM, "", "PEM Certificate"); len(got) != 2 {
		t.Errorf("certificate chain: %d results", len(got))
	}
	for _, input := range []string{"550e8400-e29b-41d4-a716-446655440000", "1700000000", "d41d8cd98f00b204e9800998ecf8427e", `{"a":1}`, "*/5 * * * *", "8.8.8.8", certPEM, jwt, "507f1f77bcf86cd799439011", "2001:db8::1"} {
		for _, r := range parse(e, input, "") {
			if strings.ContainsFunc(r.Parsed+r.Details, func(c rune) bool { return unicode.Is(unicode.Han, c) }) {
				t.Errorf("Chinese in the English result for %q: %+v", input, r)
			}
		}
	}
}

func TestUUIDTime(t *testing.T) {
	e := NewEngine(En, "", offline)
	for id, want := range map[string]string{
		"c232ab00-9414-11ec-b3c8-9f6bdeced846": "2022-02-22 19:22:22.000 UTC", // RFC 9562 examples
		"1ec9414c-232a-6b00-b3c8-9f6bdeced846": "2022-02-22 19:22:22.000 UTC",
		"017f22e2-79b0-7cc3-98c4-dc0c0c07398f": "2022-02-22 19:22:22.000 UTC",
	} {
		if got := parse(e, id, "", "UUID"); len(got) != 1 || !strings.Contains(got[0].Parsed, want) {
			t.Errorf("%s: %+v", id, got)
		}
	}
}

func TestCustomParsers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts")
	}
	dir := t.TempDir()
	script := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	stamp := script("stamp", "echo custom\n")
	config := filepath.Join(dir, "custom_parsers.json")
	if err := os.WriteFile(config, fmt.Appendf(nil, `{"parsers": [
	  {"name": "FirstLine", "match": "^first", "command": "%s", "timeoutMs": 5000, "description": "one text"},
	  {"name": "TwoLines", "match": "^two$", "command": "%s", "timeoutMs": 5000, "description": {"zh": "两行", "en": "Two lines"}},
	  {"name": "Stamp", "match": "^\\d{10}$", "command": "%s", "timeoutMs": 5000},
	  {"name": "Sleeper", "match": "^sleep$", "command": "%s", "timeoutMs": 200},
	  {"name": "BadRegex", "match": "(", "command": "%[3]s"},
	  {"name": "Script", "kind": "script", "command": "%[3]s"},
	  {"name": "Missing", "command": "/nonexistent/mcga-parser"},
	  {"name": "Off", "command": "%[3]s", "enabled": false}
	]}`, script("first", "read -r line\necho \"first:$line\"\n"), script("two", "printf 'a: 1\\nb: 2\\n'\n"), stamp, script("sleep", "sleep 5\necho late\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	e := NewEngine(Zh, config, offline)
	var custom []string
	for _, info := range e.Infos() {
		if info.Category == Custom {
			custom = append(custom, info.Name)
		}
	}
	if !slices.Equal(custom, []string{"FirstLine", "TwoLines", "Stamp", "Sleeper", "Missing"}) || len(e.Issues) != 3 {
		t.Errorf("loaded %v, issues %q", custom, e.Issues)
	}
	// A command that stops reading a large input is still a success.
	if got := parse(e, "first\n"+strings.Repeat("x", 200*1024), "", "FirstLine"); len(got) != 1 || got[0].Parsed != "first:first" {
		t.Errorf("command that stops reading stdin: %+v", got)
	}
	two := parse(e, "two", "")[0]
	if two.Parsed != "a: 1" || e.Category(two.Parser).Content(two) != "a: 1\nb: 2" {
		t.Errorf("copying takes the whole output: %+v", two)
	}
	start := time.Now()
	if got := parse(e, "sleep", ""); len(got) != 0 || time.Since(start) > 2*time.Second {
		t.Errorf("timed out command: %v after %v", got, time.Since(start))
	}
	var updates [][]string
	e.Parse(t.Context(), "1700000000", "", nil, func(r []Result) { updates = append(updates, names(r)) })
	if want := [][]string{{"Timestamp", "Data Size"}, {"Stamp", "Timestamp", "Data Size"}}; !reflect.DeepEqual(updates, want) {
		t.Errorf("streamed results %v, want %v", updates, want)
	}

	if err := os.WriteFile(config, []byte(`{"parsers": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if e := NewEngine(Zh, config, offline); len(e.Issues) != 1 {
		t.Errorf("unreadable config: %q", e.Issues)
	}
}
