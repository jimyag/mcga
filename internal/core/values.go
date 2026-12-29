package core

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"
)

func parseUUID(in input) (string, string, bool) {
	// uuid.Parse also takes braces, a URN and bare hex, which are left to others.
	if len(in.text) != 36 {
		return "", "", false
	}
	id, err := uuid.Parse(in.text)
	if err != nil {
		return "", "", false
	}
	version := int(id[6] >> 4)
	versionInfo := uuidVersion(in.Lang, version)
	details := joined(
		in.label("版本", "Version", versionInfo),
		in.label("变体", "Variant", uuidVariant(in.Lang, id[8])),
		in.label("大写", "Uppercase", strings.ToUpper(id.String())),
		"URN: urn:uuid:"+id.String(),
		in.label("高 64 位", "High 64 bits", fmt.Sprintf("0x%016x", id[:8])),
		in.label("低 64 位", "Low 64 bits", fmt.Sprintf("0x%016x", id[8:])),
	)
	created, ok := uuidTime(version, id)
	switch {
	case ok:
		line := in.label("创建时间", "Created", created.Format(utcLayout))
		details = sectioned(details, joined(in.Tr("时间信息:", "Time:"), "  "+line, "  ISO 8601: "+created.Format(isoLayout)))
		if version == 1 {
			var mac []string
			for _, b := range id[10:] {
				mac = append(mac, fmt.Sprintf("%02x", b))
			}
			node := "  " + in.label("MAC 地址", "MAC address", strings.Join(mac, ":"))
			if id[10]&1 == 1 {
				node += in.Tr(" (随机生成)", " (random)")
			}
			details = sectioned(details, joined(in.Tr("节点信息:", "Node:"), node))
		}
		return joined(versionInfo, line), details, true
	case slices.Contains([]int{2, 3, 4, 5, 8}, version):
		return joined(versionInfo, in.Tr("时间信息：无 (该版本不包含时间戳)", "Time: none (this version has no timestamp)")),
			sectioned(details, in.Tr("时间信息：该版本不包含时间戳", "Time: this version has no timestamp")), true
	}
	return joined(versionInfo, in.Tr("时间信息：无法解析", "Time: cannot be read")), details, true
}

func uuidVersion(l Lang, version int) string {
	switch version {
	case 1:
		return l.Tr("v1 (基于时间和 MAC 地址)", "v1 (time and MAC address)")
	case 2:
		return "v2 (DCE Security)"
	case 3:
		return l.Tr("v3 (基于 MD5 哈希)", "v3 (MD5 hash)")
	case 4:
		return l.Tr("v4 (随机生成)", "v4 (random)")
	case 5:
		return l.Tr("v5 (基于 SHA-1 哈希)", "v5 (SHA-1 hash)")
	case 6:
		return l.Tr("v6 (有序时间戳)", "v6 (ordered time)")
	case 7:
		return l.Tr("v7 (Unix 时间戳)", "v7 (Unix time)")
	case 8:
		return l.Tr("v8 (自定义)", "v8 (custom)")
	}
	return l.Tr("未知版本", "Unknown version")
}

func uuidVariant(l Lang, b byte) string {
	switch {
	case b&0x80 == 0:
		return l.Tr("NCS 向后兼容", "NCS backward compatible")
	case b&0xc0 == 0x80:
		return "RFC 4122"
	case b&0xe0 == 0xc0:
		return l.Tr("Microsoft 向后兼容", "Microsoft backward compatible")
	}
	return l.Tr("保留给未来定义", "Reserved for future use")
}

func uuidTime(version int, id uuid.UUID) (time.Time, bool) {
	// 100 ns ticks from the Gregorian epoch of 1582 to the Unix one.
	const epochOffset = 122_192_928_000_000_000
	low, mid, high := uint64(binary.BigEndian.Uint32(id[:4])), uint64(binary.BigEndian.Uint16(id[4:6])), uint64(binary.BigEndian.Uint16(id[6:8])&0x0fff)
	var ticks uint64
	switch version {
	case 1:
		ticks = low | mid<<32 | high<<48
	case 6:
		ticks = low<<28 | mid<<12 | high
	case 7:
		return time.UnixMilli(int64(low<<16 | mid)).UTC(), true
	default:
		return time.Time{}, false
	}
	if ticks < epochOffset {
		return time.Time{}, false
	}
	ticks -= epochOffset
	return time.Unix(int64(ticks/10_000_000), int64(ticks%10_000_000)*100).UTC(), true
}

var objectIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{24}$`)

func parseObjectID(in input) (string, string, bool) {
	if !objectIDPattern.MatchString(in.text) {
		return "", "", false
	}
	b, err := hex.DecodeString(in.text)
	if err != nil {
		return "", "", false
	}
	seconds := binary.BigEndian.Uint32(b)
	created := unixSeconds(int64(seconds))
	return joined(
			in.Tr("创建时间", "Created")+": "+created.Format(utcSecondLayout),
			in.Tr("随机值", "Random")+": "+hex.EncodeToString(b[4:9]),
			fmt.Sprintf("%s: %d", in.Tr("计数器", "Counter"), uint32(b[9])<<16|uint32(b[10])<<8|uint32(b[11])),
		), joined(
			fmt.Sprintf("%s: %d", in.Tr("时间戳", "Timestamp"), seconds),
			"ISO 8601: "+created.Format(isoLayout),
		), true
}

var hexPattern = regexp.MustCompile(`^[0-9a-fA-F]+$`)

func parseHash(in input) (string, string, bool) {
	kind := map[int]string{32: "MD5", 40: "SHA-1", 56: "SHA-224", 64: "SHA-256", 96: "SHA-384", 128: "SHA-512"}[len(in.text)]
	if kind == "" || !hexPattern.MatchString(in.text) {
		return "", "", false
	}
	return joined(
		in.label("类型", "Type", kind),
		in.label("长度", "Length", fmt.Sprintf(in.Tr("%d hex 字符", "%d hex characters"), len(in.text))),
	), "", true
}

func parseTimestamp(in input) (string, string, bool) {
	if !isDigits(in.text) {
		return "", "", false
	}
	value, err := strconv.ParseInt(in.text, 10, 64)
	if err != nil {
		return "", "", false
	}
	var unit string
	var perSecond int64
	switch len(in.text) {
	case 10:
		unit, perSecond = in.Tr("秒", "seconds"), 1
	case 13:
		unit, perSecond = in.Tr("毫秒", "milliseconds"), 1e3
	case 16:
		unit, perSecond = in.Tr("微秒", "microseconds"), 1e6
	case 17:
		unit, perSecond = in.Tr("百纳秒", "100-nanosecond ticks"), 1e7
	case 19:
		unit, perSecond = in.Tr("纳秒", "nanoseconds"), 1e9
	default:
		return "", "", false
	}
	if value/perSecond > 4_102_444_800 { // the year 2100
		return "", "", false
	}
	date := time.Unix(value/perSecond, value%perSecond*(1e9/perSecond)).UTC()
	formatted := date.Format(utcLayout)
	precision := in.label("精度", "Precision", unit)
	return joined(precision, in.label("时间", "Time", formatted)), joined(
		in.label("原始值", "Raw value", in.text), precision, "UTC: "+formatted, "ISO 8601: "+date.Format(isoLayout),
	), true
}

// statusPhrases are codes that net/http words differently or leaves out.
var statusPhrases = map[int]string{
	203: "Non-Authoritative Information", 208: "Already Reported",
	413: "Content Too Large", 414: "URI Too Long", 416: "Range Not Satisfiable", 422: "Unprocessable Content",
}

func parseHTTPStatus(in input) (string, string, bool) {
	if len(in.text) != 3 || !isDigits(in.text) {
		return "", "", false
	}
	code, _ := strconv.Atoi(in.text)
	phrase := statusPhrases[code]
	if phrase == "" {
		phrase = http.StatusText(code)
	}
	if phrase == "" {
		return "", "", false
	}
	class := [...]string{
		1: in.Tr("信息响应", "Informational"), 2: in.Tr("成功", "Success"), 3: in.Tr("重定向", "Redirection"),
		4: in.Tr("客户端错误", "Client error"), 5: in.Tr("服务端错误", "Server error"),
	}[code/100]
	return joined(fmt.Sprintf("%d %s", code, phrase), in.label("类型", "Class", class)), "", true
}

func parseNumberBase(in input) (string, string, bool) {
	lower := strings.ToLower(in.text)
	base, digits := 10, in.text
	for prefix, b := range map[string]int{"0x": 16, "0b": 2, "0o": 8} {
		if rest, ok := strings.CutPrefix(lower, prefix); ok {
			base, digits = b, rest
		}
	}
	if base == 10 && (len(digits) > 9 || !isDigits(digits)) {
		return "", "", false
	}
	value, err := strconv.ParseUint(digits, base, 64)
	if err != nil {
		return "", "", false
	}
	return joined(
		in.label("输入进制", "Input base", strconv.Itoa(base)),
		fmt.Sprintf("DEC: %d", value), fmt.Sprintf("HEX: 0x%X", value), fmt.Sprintf("OCT: 0o%o", value), fmt.Sprintf("BIN: 0b%b", value),
	), "", true
}

type dataUnit struct {
	symbol  string
	aliases []string
	bytes   float64
}

var dataUnits = func() []dataUnit {
	units := []dataUnit{
		{"bit", []string{"b", "bits", "位", "比特"}, 0.125},
		{"B", []string{"byte", "bytes", "Byte", "Bytes", "字节"}, 1},
	}
	for i, p := range []string{"k", "M", "G", "T", "P", "E"} {
		bytes := math.Pow(1000, float64(i+1))
		if i == 0 {
			units = append(units, dataUnit{"kbit", []string{"kb", "Kb", "Kbit"}, bytes / 8}, dataUnit{"kB", []string{"KB", "k", "K"}, bytes})
			continue
		}
		units = append(units, dataUnit{p + "bit", []string{p + "b"}, bytes / 8}, dataUnit{p + "B", []string{p}, bytes})
	}
	for i, p := range []string{"K", "M", "G", "T", "P", "E"} {
		bytes := math.Pow(1024, float64(i+1))
		units = append(units, dataUnit{p + "ibit", []string{p + "ib"}, bytes / 8}, dataUnit{p + "iB", []string{p + "i"}, bytes})
	}
	return units
}()

var quantityPattern = regexp.MustCompile(`^\+?([0-9]+(?:\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?\s*([A-Za-z]+|字节|位|比特)?$`)

func parseQuantity(text string) (bytes float64, suffix, symbol string, ok bool) {
	m := quantityPattern.FindStringSubmatch(text)
	if m == nil {
		return 0, "", "", false
	}
	value, err := strconv.ParseFloat(m[1]+m[2], 64)
	// A nonzero number too small for a float reads as zero, which is no answer.
	if err != nil || value == 0 && strings.ContainsAny(m[1], "123456789") {
		return 0, "", "", false
	}
	suffix = m[3]
	name := suffix
	if name == "" {
		name = "B"
	}
	i := slices.IndexFunc(dataUnits, func(u dataUnit) bool { return u.symbol == name || slices.Contains(u.aliases, name) })
	if i < 0 {
		return 0, "", "", false
	}
	bytes = value * dataUnits[i].bytes
	return bytes, suffix, dataUnits[i].symbol, !math.IsInf(bytes, 0) && (value == 0 || bytes > 0)
}

// convertUnits lists the size in every unit under the heading.
func convertUnits(in input, heading string, bytes float64, per string) (string, string, bool) {
	lines := []string{
		heading,
		in.Tr("bit = 位；B = 字节；1 B = 8 bit", "bit = bit; B = byte; 1 B = 8 bit"),
		in.Tr("十进制前缀 = 1000；二进制前缀 (Ki/Mi/…) = 1024", "Decimal prefixes = 1000; binary prefixes (Ki/Mi/…) = 1024"),
		in.Tr("结果最多保留 12 位有效数字", "Results use up to 12 significant digits"),
	}
	for _, u := range dataUnits {
		converted := bytes / u.bytes
		if math.IsInf(converted, 0) || bytes != 0 && converted == 0 {
			return "", "", false
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s %[1]s%[2]s", u.symbol, per, plainNumber(converted)))
	}
	return joined(lines...), "", true
}

// plainNumber writes up to 12 significant digits, never in scientific notation.
func plainNumber(v float64) string {
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func parseDataSize(in input) (string, string, bool) {
	bytes, suffix, symbol, ok := parseQuantity(in.text)
	if !ok {
		return "", "", false
	}
	heading := in.text + " → " + symbol
	if suffix == "" {
		heading = in.Tr("无单位数字，按字节 (B) 换算", "Unitless number interpreted as bytes (B)")
	}
	return convertUnits(in, heading, bytes, "")
}

func parseDataRate(in input) (string, string, bool) {
	for _, per := range []string{"/s", "/秒", "ps"} {
		quantity, ok := strings.CutSuffix(in.text, per)
		if !ok {
			continue
		}
		bytes, suffix, symbol, ok := parseQuantity(quantity)
		if !ok || suffix == "" {
			return "", "", false
		}
		return convertUnits(in, in.text+" → "+symbol+"/s", bytes, "/s")
	}
	return "", "", false
}
