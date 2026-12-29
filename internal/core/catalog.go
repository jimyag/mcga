package core

// catalog describes the built-in parsers for the settings window.
var catalog = map[string]ParserInfo{
	"GitHub": {
		Category: Network,
		Zh:       "通过已登录的 gh 查询 GitHub 仓库简介、PR 和 Issue 标题。同一链接只查一次。",
		En:       "Uses gh to look up repository descriptions and PR or issue titles once per distinct GitHub link.",
		Examples: []Example{
			{Input: "https://github.com/jimyag/mcga/pull/1/files", Zh: "显示 jimyag/mcga #1 的标题。", En: "Shows the title of jimyag/mcga #1."},
		},
	},
	"Video Download": {
		Category: Network,
		Zh:       "解析视频信息并提供预览，确认有视频后可下载最高画质到 Downloads。",
		En:       "Resolves video metadata with a preview; confirmed videos can be downloaded at the best quality to Downloads.",
		Examples: []Example{
			{Input: "https://www.bilibili.com/video/BV1xx411c7mD", Zh: "先解析视频信息，成功后显示预览和下载按钮。", En: "Resolves video metadata before showing preview and download controls."},
		},
	},
	"Data Rate": {
		Category: Identifier,
		Zh:       "本地换算带宽和传输速率，区分 Mbps/Gbps、MB/s、MiB/s，1 Byte = 8 bit。",
		En:       "Locally converts bandwidth and transfer rates, distinguishing Mbps/Gbps, MB/s, and MiB/s; 1 byte = 8 bits.",
		Examples: []Example{
			{Input: "100 Mbps", Zh: "输出 12.5 MB/s 和 11.9209289551 MiB/s 等。", En: "Shows 12.5 MB/s, 11.9209289551 MiB/s, and more."},
		},
	},
	"JWT": {
		Category: Identifier,
		Zh:       "本地解码 JWT 的 Header、Payload 和时间声明，不验证签名。",
		En:       "Locally decodes JWT headers, payloads, and time claims without verifying signatures.",
		Examples: []Example{
			{Input: "eyJhbGciOiJub25lIn0.eyJzdWIiOiJkZW1vIn0.", Zh: "输出 Header、Payload，并标注未验证签名。", En: "Shows header and payload with an unverified-signature label."},
		},
	},
	"Data Size": {
		Category: Identifier,
		Zh:       "换算 bit/Byte 和 kB/MB、KiB/MiB 等单位。无单位的非负数字按字节换算，结果最多 12 位有效数字。",
		En:       "Converts bits, bytes, decimal and binary sizes. Unitless nonnegative numbers are bytes; results use up to 12 significant digits.",
		Examples: []Example{
			{Input: "1048576", Zh: "按字节换算，输出 1 MiB、1.048576 MB 等。", En: "Interprets bytes and shows 1 MiB, 1.048576 MB, and more."},
			{Input: "8 Mb", Zh: "区分位和字节，输出 1 MB。", En: "Distinguishes bits from bytes and shows 1 MB."},
		},
	},
	"PEM Certificate": {
		Category: Identifier,
		Zh:       "本地解析 PEM X.509 证书或证书链的主体、签发者、有效期、备用名称和 SHA-256 指纹，不验证信任链。",
		En:       "Locally reads PEM X.509 certificates or chains: subject, issuer, validity, SANs, and SHA-256 fingerprints. Does not verify trust.",
	},
	"SSH Public Key": {
		Category: Identifier,
		Zh:       "解析 OpenSSH 格式的 RSA、DSA、ECDSA、Ed25519 公钥，显示类型、位数、SHA256 指纹和注释。",
		En:       "Reads OpenSSH RSA, DSA, ECDSA, and Ed25519 public keys: type, bits, SHA256 fingerprint, and comment.",
	},
	"MAC Address": {
		Category: Network,
		Zh:       "识别冒号、短横线、点分或连续十六进制 MAC 地址，输出标准形式及单播/组播、全局/本地管理属性。",
		En:       "Normalizes colon, hyphen, dotted, or compact MAC addresses and shows unicast/multicast and universal/local administration.",
		Examples: []Example{
			{Input: "02:11:22:33:44:55", Zh: "输出标准地址、单播和本地管理属性。", En: "Shows the normalized address, unicast, and local administration."},
		},
	},
	"UUID Generator": {
		Category: Generator,
		Zh:       "输入 uuid 生成 UUID v7。",
		En:       "Generates a UUID v7 from the keyword uuid.",
		Examples: []Example{
			{Input: "uuid", Zh: "输出一个新的 UUID v7。", En: "Outputs a new UUID v7."},
		},
	},
	"Timestamp Generator": {
		Category: Generator,
		Zh:       "输入 ts 或 timestamp 生成当前秒级时间戳。",
		En:       "Generates the current Unix timestamp from ts or timestamp.",
		Examples: []Example{
			{Input: "ts", Zh: "输出当前 Unix 秒级时间戳。", En: "Outputs current Unix timestamp in seconds."},
		},
	},
	"Time Generator": {
		Category: Generator,
		Zh:       "输入 time 生成当前 RFC3339 时间。",
		En:       "Generates current RFC3339 time from time.",
		Examples: []Example{
			{Input: "time", Zh: "输出当前 RFC3339 时间。", En: "Outputs current RFC3339 time."},
		},
	},
	"ObjectID Generator": {
		Category: Generator,
		Zh:       "输入 objectid 或 oid 生成 MongoDB ObjectID。",
		En:       "Generates a MongoDB ObjectID from objectid or oid.",
		Examples: []Example{
			{Input: "objectid", Zh: "输出一个新的 24 位 ObjectID。", En: "Outputs a new 24-character ObjectID."},
		},
	},
	"Base64 Encode": {
		Category: Generator,
		Zh:       "输入 b64，对上一条剪切板内容做 Base64 编码。",
		En:       "Encodes previous clipboard text as Base64 when b64 is copied.",
		Examples: []Example{
			{Input: "上一条剪切板：hello world\n当前剪切板：b64", Zh: "输出 aGVsbG8gd29ybGQ=。", En: "Outputs aGVsbG8gd29ybGQ=."},
		},
	},
	"Base64 Decode": {
		Category: Generator,
		Zh:       "输入 db64，对上一条剪切板内容做 Base64 解码。",
		En:       "Decodes previous clipboard Base64 text when db64 is copied.",
		Examples: []Example{
			{Input: "上一条剪切板：aGVsbG8gd29ybGQ=\n当前剪切板：db64", Zh: "输出 hello world。", En: "Outputs hello world."},
		},
	},
	"Password Generator": {
		Category: Generator,
		Zh:       "输入 pswd 或 pswd N 生成随机密码。",
		En:       "Generates a random password from pswd or pswd N.",
		Examples: []Example{
			{Input: "pswd 32", Zh: "输出 32 位随机密码。", En: "Outputs a 32-character random password."},
		},
	},
	"CIDR": {
		Category: Network,
		Zh:       "解析 IPv4 CIDR 网段、网络地址、广播地址和可用范围。",
		En:       "Parses IPv4 CIDR networks, broadcast address, and usable range.",
		Examples: []Example{
			{Input: "192.168.1.20/24", Zh: "输出网络地址 192.168.1.0、广播地址和可用范围。", En: "Outputs network address 192.168.1.0, broadcast address, and usable range."},
		},
	},
	"UUID": {
		Category: Identifier,
		Zh:       "解析 UUID 版本、变体，以及 v1/v6/v7 中的时间信息。",
		En:       "Parses UUID version, variant, and timestamp for v1/v6/v7.",
		Examples: []Example{
			{Input: "550e8400-e29b-41d4-a716-446655440000", Zh: "输出 UUID 版本、变体和大写/URN 形式。", En: "Outputs UUID version, variant, uppercase form, and URN."},
		},
	},
	"ObjectID": {
		Category: Identifier,
		Zh:       "解析 MongoDB ObjectID 的创建时间、随机值和计数器。",
		En:       "Parses MongoDB ObjectID creation time, random bytes, and counter.",
		Examples: []Example{
			{Input: "507f1f77bcf86cd799439011", Zh: "输出创建时间、随机值和计数器。", En: "Outputs creation time, random bytes, and counter."},
		},
	},
	"Hash": {
		Category: Identifier,
		Zh:       "按十六进制长度识别 MD5、SHA-1、SHA-256 等摘要。",
		En:       "Identifies common hex digest algorithms by length.",
		Examples: []Example{
			{Input: "d41d8cd98f00b204e9800998ecf8427e", Zh: "输出类型 MD5 和摘要长度。", En: "Outputs MD5 and digest length."},
		},
	},
	"IPv6": {
		Category: Network,
		Zh:       "解析 IPv6 地址类型、压缩格式和展开格式。",
		En:       "Parses IPv6 address type, compressed form, and expanded form.",
		Examples: []Example{
			{Input: "2001:db8::1", Zh: "输出地址类型、压缩格式和展开格式。", En: "Outputs address type, compressed form, and expanded form."},
		},
	},
	"IP": {
		Category: Network,
		Zh:       "识别公网 IPv4，并尝试查询地理位置。",
		En:       "Recognizes public IPv4 addresses and looks up geolocation.",
		Examples: []Example{
			{Input: "8.8.8.8", Zh: "输出公网 IP 信息，网络可用时包含地理位置。", En: "Outputs public IP info and geolocation when available."},
		},
	},
	"Timestamp": {
		Category: Time,
		Zh:       "解析 10/13/16/17/19 位 Unix 时间戳。",
		En:       "Parses 10/13/16/17/19 digit Unix timestamps.",
		Examples: []Example{
			{Input: "1700000000", Zh: "输出精度为秒和对应 UTC 时间。", En: "Outputs seconds precision and corresponding UTC time."},
		},
	},
	"HTTP Status": {
		Category: Identifier,
		Zh:       "解释常见 HTTP 状态码。",
		En:       "Explains common HTTP status codes.",
		Examples: []Example{
			{Input: "404", Zh: "输出 404 Not Found，类型为客户端错误。", En: "Outputs 404 Not Found as a client error."},
		},
	},
	"Number Base": {
		Category: Identifier,
		Zh:       "在二进制、八进制、十进制、十六进制之间转换整数。",
		En:       "Converts integers between binary, octal, decimal, and hexadecimal.",
		Examples: []Example{
			{Input: "0xff", Zh: "输出 DEC 255、HEX 0xFF、OCT 0o377、BIN 0b11111111。", En: "Outputs DEC 255, HEX 0xFF, OCT 0o377, and BIN 0b11111111."},
		},
	},
	"Cron": {
		Category: Time,
		Zh:       "解释 5 或 6 字段 Cron 表达式和常见宏。",
		En:       "Explains 5/6-field cron expressions and common macros.",
		Examples: []Example{
			{Input: "*/5 * * * *", Zh: "输出每 5 分钟等字段解释。", En: "Outputs field explanations such as every 5 minutes."},
		},
	},
	"URL": {
		Category: Network,
		Zh:       "拆解 URL 的 scheme、host、path、fragment 和 query 参数。",
		En:       "Breaks down URL scheme, host, path, fragment, and query parameters.",
		Examples: []Example{
			{Input: "https://example.com/a?x=1&name=mcga", Zh: "输出 scheme、host、path 和 query 参数表。", En: "Outputs scheme, host, path, and query parameters."},
		},
	},
	"JSON": {
		Category: DataFormat,
		Zh:       "识别并格式化严格 JSON 对象或数组。",
		En:       "Recognizes and pretty-prints strict JSON objects or arrays.",
		Examples: []Example{
			{Input: "{\"hello\":\"world\"}", Zh: "输出格式化后的 JSON。", En: "Outputs pretty-printed JSON."},
		},
	},
	"JSON5": {
		Category: DataFormat,
		Zh:       "识别常见 JSON5/JSONC 写法，包括注释和 trailing comma。",
		En:       "Recognizes common JSON5/JSONC forms such as comments and trailing commas.",
		Examples: []Example{
			{Input: "{hello: \"world\",}", Zh: "输出转换后的格式化 JSON。", En: "Outputs normalized pretty-printed JSON."},
		},
	},
	"XML": {
		Category: DataFormat,
		Zh:       "识别并格式化 XML，展示根节点。",
		En:       "Recognizes and pretty-prints XML, showing the root element.",
		Examples: []Example{
			{Input: "<root><item>1</item></root>", Zh: "输出 Root: root 和格式化 XML。", En: "Outputs Root: root and formatted XML."},
		},
	},
	"TOML": {
		Category: DataFormat,
		Zh:       "识别并轻量格式化 TOML 配置片段。",
		En:       "Recognizes and lightly formats TOML snippets.",
		Examples: []Example{
			{Input: "name = \"mcga\"\ncount = 1", Zh: "输出 TOML 大小和格式化后的键值。", En: "Outputs TOML size and formatted key-value lines."},
		},
	},
	"YAML": {
		Category: DataFormat,
		Zh:       "识别 YAML map 或 sequence 并格式化。",
		En:       "Recognizes and formats YAML maps or sequences.",
		Examples: []Example{
			{Input: "hello: world\ncount: 1", Zh: "输出 YAML 类型和格式化内容。", En: "Outputs YAML type and formatted content."},
		},
	},
	"HTML Entity": {
		Category: Text,
		Zh:       "解码 HTML entities，包括命名实体、十进制和十六进制数字实体。",
		En:       "Decodes named, decimal, and hexadecimal HTML entities.",
		Examples: []Example{
			{Input: "hello &amp; world", Zh: "输出 hello & world。", En: "Outputs hello & world."},
		},
	},
	"Unicode Escape": {
		Category: Text,
		Zh:       "解码 \\uXXXX、\\u{XXXX} Unicode 转义为 UTF-8 文本。",
		En:       "Decodes \\uXXXX and \\u{XXXX} Unicode escapes into UTF-8 text.",
		Examples: []Example{
			{Input: "\\u4F60\\u597D", Zh: "输出 你好。", En: "Outputs 你好."},
		},
	},
	"Base64": {
		Category: Text,
		Zh:       "识别并解码可打印 UTF-8 Base64 文本。",
		En:       "Recognizes and decodes printable UTF-8 Base64 text.",
		Examples: []Example{
			{Input: "aGVsbG8gd29ybGQ=", Zh: "输出 hello world。", En: "Outputs hello world."},
		},
	},
	"DNS": {
		Category: Network,
		Zh:       "识别域名并通过 DoH 查询 A、AAAA、CNAME 记录。",
		En:       "Recognizes domains and queries A, AAAA, and CNAME records via DoH.",
		Examples: []Example{
			{Input: "example.com", Zh: "输出 A/AAAA/CNAME 查询结果。", En: "Outputs A/AAAA/CNAME lookup results."},
		},
	},
}
