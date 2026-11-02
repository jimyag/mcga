using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Security.Cryptography.X509Certificates;
using System.Text;
using System.Text.Json;
using System.Text.RegularExpressions;

namespace MCGA.MCGACore
{
    internal static class DataUnits
    {
        private static readonly Regex Pattern = ParserUtilities.GetRegex(
            @"^\+?([0-9]+(?:\.[0-9]*)?|\.[0-9]+)([eE][+-]?[0-9]+)?\s*([A-Za-z]+|字节|位|比特)?$");

        public sealed record Unit(string Symbol, string[] Aliases, double Bytes);
        public sealed record Quantity(double Bytes, string Suffix, string Symbol);

        public static readonly List<Unit> Units = BuildUnits();

        private static List<Unit> BuildUnits()
        {
            var units = new List<Unit>
            {
                new Unit("bit", new[] { "b", "bits", "位", "比特" }, 0.125),
                new Unit("B", new[] { "byte", "bytes", "Byte", "Bytes", "字节" }, 1)
            };
            string[] decimalPrefixes = { "k", "M", "G", "T", "P", "E" };
            for (int index = 0; index < decimalPrefixes.Length; index++)
            {
                string prefix = decimalPrefixes[index];
                double bytes = Math.Pow(1000, index + 1);
                units.Add(new Unit(
                    prefix + "bit",
                    index == 0 ? new[] { "kb", "Kb", "Kbit" } : new[] { prefix + "b" },
                    bytes / 8));
                units.Add(new Unit(
                    index == 0 ? "kB" : prefix + "B",
                    index == 0 ? new[] { "KB", "k", "K" } : new[] { prefix },
                    bytes));
            }
            string[] binaryPrefixes = { "K", "M", "G", "T", "P", "E" };
            for (int index = 0; index < binaryPrefixes.Length; index++)
            {
                string prefix = binaryPrefixes[index];
                double bytes = Math.Pow(1024, index + 1);
                units.Add(new Unit(prefix + "ibit", new[] { prefix + "ib" }, bytes / 8));
                units.Add(new Unit(prefix + "iB", new[] { prefix + "i" }, bytes));
            }
            return units;
        }

        public static Quantity? Parse(string content)
        {
            var match = ParserUtilities.FullMatch(Pattern, content);
            if (match == null) return null;
            string suffix = match.Groups[3].Value;
            if (!double.TryParse(
                    match.Groups[1].Value + match.Groups[2].Value,
                    NumberStyles.Float,
                    CultureInfo.InvariantCulture,
                    out double value)
                || !double.IsFinite(value)
                || (value == 0 && !match.Groups[1].Value.All(character => character is '0' or '.')))
            {
                return null;
            }

            string lookup = suffix.Length == 0 ? "B" : suffix;
            var unit = Units.FirstOrDefault(item => item.Symbol == lookup || item.Aliases.Contains(lookup));
            if (unit == null) return null;
            double bytes = value * unit.Bytes;
            if (!double.IsFinite(bytes) || (value != 0 && bytes <= 0)) return null;
            return new Quantity(bytes, suffix, unit.Symbol);
        }

        public static List<string>? Lines(double bytes, bool perSecond)
        {
            var lines = new List<string>();
            foreach (var unit in Units)
            {
                double converted = bytes / unit.Bytes;
                if (!double.IsFinite(converted) || (bytes != 0 && converted <= 0)) return null;
                string symbol = unit.Symbol + (perSecond ? "/s" : "");
                lines.Add($"{symbol}: {converted.ToString("G12", CultureInfo.InvariantCulture)} {symbol}");
            }
            return lines;
        }
    }

    public sealed class DataSizeParser : IContentParser
    {
        public string Name => "Data Size";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            var input = DataUnits.Parse(content);
            var lines = input == null ? null : DataUnits.Lines(input.Bytes, false);
            if (input == null || lines == null) return new List<ParseResult>();
            string heading = input.Suffix.Length == 0
                ? "无单位数字，按字节 (B) 换算"
                : $"{content} → {input.Symbol}";
            var output = new[] { heading }
                .Concat(new[]
                {
                    "bit = 位；B = 字节；1 B = 8 bit",
                    "十进制前缀 = 1000；二进制前缀 (Ki/Mi/…) = 1024",
                    "结果最多保留 12 位有效数字"
                })
                .Concat(lines);
            return new List<ParseResult>
            {
                new ParseResult(Name, content, string.Join("\n", output))
            };
        }
    }

    public sealed class DataRateParser : IContentParser
    {
        public string Name => "Data Rate";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            string quantity;
            if (content.EndsWith("/s", StringComparison.Ordinal)) quantity = content[..^2];
            else if (content.EndsWith("/秒", StringComparison.Ordinal)) quantity = content[..^2];
            else if (content.EndsWith("ps", StringComparison.Ordinal)) quantity = content[..^2];
            else return new List<ParseResult>();

            var input = DataUnits.Parse(quantity);
            if (input == null || input.Suffix.Length == 0) return new List<ParseResult>();
            var lines = DataUnits.Lines(input.Bytes, true);
            if (lines == null) return new List<ParseResult>();
            var output = new[] { $"{content} → {input.Symbol}/s" }
                .Concat(new[]
                {
                    "bit = 位；B = 字节；1 B = 8 bit",
                    "十进制前缀 = 1000；二进制前缀 (Ki/Mi/…) = 1024",
                    "结果最多保留 12 位有效数字"
                })
                .Concat(lines);
            return new List<ParseResult>
            {
                new ParseResult(Name, content, string.Join("\n", output))
            };
        }
    }

    public sealed class UnicodeEscapeParser : IContentParser
    {
        private static readonly Regex Pattern = ParserUtilities.GetRegex(@"\\u(?:\{[0-9a-fA-F]{1,6}\}|[0-9a-fA-F]{4})");

        public string Name => "Unicode Escape";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            if (content.Length > 64 * 1024 || !Pattern.IsMatch(content)) return new List<ParseResult>();
            string decoded = Decode(content);
            if (decoded == content) return new List<ParseResult>();
            return new List<ParseResult>
            {
                new ParseResult(
                    Name,
                    content,
                    decoded,
                    $"原始长度：{content.Length}\n解码长度：{decoded.Length}")
            };
        }

        private static string Decode(string value)
        {
            var output = new StringBuilder();
            for (int index = 0; index < value.Length;)
            {
                if (value[index] != '\\' || index + 1 >= value.Length || value[index + 1] != 'u')
                {
                    output.Append(value[index++]);
                    continue;
                }

                if (index + 2 < value.Length && value[index + 2] == '{')
                {
                    int close = value.IndexOf('}', index + 3);
                    if (close > index + 3 && close - index - 3 <= 6
                        && int.TryParse(value[(index + 3)..close], NumberStyles.HexNumber, CultureInfo.InvariantCulture, out int codePoint)
                        && codePoint <= 0x10FFFF
                        && (codePoint < 0xD800 || codePoint > 0xDFFF))
                    {
                        output.Append(char.ConvertFromUtf32(codePoint));
                        index = close + 1;
                        continue;
                    }
                }

                if (index + 6 <= value.Length
                    && ushort.TryParse(value.Substring(index + 2, 4), NumberStyles.HexNumber, CultureInfo.InvariantCulture, out ushort codeUnit))
                {
                    if (codeUnit is >= 0xD800 and <= 0xDBFF
                        && index + 12 <= value.Length
                        && value[index + 6] == '\\'
                        && value[index + 7] == 'u'
                        && ushort.TryParse(value.Substring(index + 8, 4), NumberStyles.HexNumber, CultureInfo.InvariantCulture, out ushort low)
                        && low is >= 0xDC00 and <= 0xDFFF)
                    {
                        output.Append(char.ConvertFromUtf32(0x10000 + ((codeUnit - 0xD800) << 10) + (low - 0xDC00)));
                        index += 12;
                        continue;
                    }
                    if (codeUnit is < 0xD800 or > 0xDFFF)
                    {
                        output.Append((char)codeUnit);
                        index += 6;
                        continue;
                    }
                }

                output.Append(value[index++]);
            }
            return output.ToString();
        }
    }

    public sealed class JWTParser : IContentParser
    {
        private static readonly Regex SegmentPattern = ParserUtilities.GetRegex("^[A-Za-z0-9_-]+$");

        public string Name => "JWT";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            string token = content.StartsWith("bearer ", StringComparison.OrdinalIgnoreCase)
                ? content[7..].Trim()
                : content;
            var parts = token.Split('.');
            if (parts.Length != 3) return new List<ParseResult>();
            using var header = ParseObject(parts[0]);
            using var payload = ParseObject(parts[1]);
            if (header == null || payload == null) return new List<ParseResult>();
            var headerRoot = header.RootElement;
            if (!headerRoot.TryGetProperty("alg", out var alg) || alg.ValueKind != JsonValueKind.String)
            {
                return new List<ParseResult>();
            }
            string algorithm = alg.GetString() ?? "";
            if (algorithm.Length == 0) return new List<ParseResult>();
            if (parts[2].Length == 0 ? algorithm != "none" : Decode(parts[2]) == null)
            {
                return new List<ParseResult>();
            }

            var lines = new List<string>
            {
                $"算法：{algorithm}",
                "签名：未验证（仅解码）"
            };
            var payloadRoot = payload.RootElement;
            foreach (var (claim, label) in new[]
                     {
                         ("iat", "签发时间"),
                         ("nbf", "生效时间"),
                         ("exp", "到期时间")
                     })
            {
                if (!TryNumericDate(payloadRoot, claim, out double seconds)) continue;
                lines.Add($"{label}：{ParserUtilities.UtcSecondString(DateTimeOffset.FromUnixTimeMilliseconds((long)(seconds * 1000)).UtcDateTime)}");
            }
            if (TryNumericDate(payloadRoot, "exp", out double expiration))
            {
                lines.Add($"时间状态：{(expiration <= DateTimeOffset.UtcNow.ToUnixTimeMilliseconds() / 1000.0 ? "已到期（未验证声明）" : "尚未到期（未验证声明）")}");
            }
            lines.Add("");
            lines.Add("Header:");
            lines.Add(Pretty(headerRoot));
            lines.Add("");
            lines.Add("Payload:");
            lines.Add(Pretty(payloadRoot));
            return new List<ParseResult> { new ParseResult(Name, content, string.Join("\n", lines)) };
        }

        private static JsonDocument? ParseObject(string text)
        {
            var data = Decode(text);
            if (data == null) return null;
            try
            {
                var document = JsonDocument.Parse(data);
                return document.RootElement.ValueKind == JsonValueKind.Object ? document : null;
            }
            catch
            {
                return null;
            }
        }

        private static byte[]? Decode(string text)
        {
            if (!SegmentPattern.IsMatch(text)) return null;
            return ParserUtilities.DataFromBase64Variants(text)?.Data;
        }

        private static string Pretty(JsonElement element)
        {
            return JsonSerializer.Serialize(element, new JsonSerializerOptions { WriteIndented = true });
        }

        private static bool TryNumericDate(JsonElement root, string claim, out double value)
        {
            value = 0;
            if (!root.TryGetProperty(claim, out var property) || property.ValueKind != JsonValueKind.Number)
            {
                return false;
            }
            if (!property.TryGetDouble(out value) || !double.IsFinite(value) || Math.Abs(value) > 253_402_300_799)
            {
                return false;
            }
            return true;
        }
    }

    public sealed class PEMCertificateParser : IContentParser
    {
        public string Name => "PEM Certificate";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            if (!content.Contains("-----BEGIN CERTIFICATE-----", StringComparison.Ordinal)) return new List<ParseResult>();
            try
            {
                var certificates = new X509Certificate2Collection();
                certificates.ImportFromPem(content);
                if (certificates.Count == 0) return new List<ParseResult>();
                var results = new List<ParseResult>();
                foreach (var certificate in certificates)
                {
                    var lines = new List<string>
                    {
                        $"主体：{certificate.Subject}",
                        $"签发者：{certificate.Issuer}",
                        $"序列号：{certificate.SerialNumber}",
                        $"起始时间：{ParserUtilities.UtcSecondString(certificate.NotBefore.ToUniversalTime())}",
                        $"截止时间：{ParserUtilities.UtcSecondString(certificate.NotAfter.ToUniversalTime())}"
                    };
                    var san = certificate.Extensions
                        .OfType<X509SubjectAlternativeNameExtension>()
                        .FirstOrDefault();
                    if (san != null)
                    {
                        lines.Add($"备用名称：{san.Format(false)}");
                    }
                    int? bits = certificate.GetRSAPublicKey()?.KeySize
                        ?? certificate.GetECDsaPublicKey()?.KeySize;
                    if (bits.HasValue) lines.Add($"公钥位数：{bits.Value}");
                    lines.Add($"SHA-256: {Convert.ToHexString(SHA256.HashData(certificate.RawData)).ToLowerInvariant()}");
                    lines.Add("验证：仅解析，未验证信任链");
                    results.Add(new ParseResult(Name, content, string.Join("\n", lines)));
                }
                return results;
            }
            catch
            {
                return new List<ParseResult>();
            }
        }
    }

    public sealed class SSHPublicKeyParser : IContentParser
    {
        public string Name => "SSH Public Key";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            if (content.Any(character => character is '\r' or '\n')) return new List<ParseResult>();
            var parts = content.Split((char[]?)null, 3, StringSplitOptions.RemoveEmptyEntries);
            if (parts.Length < 2) return new List<ParseResult>();
            byte[] encoded;
            try
            {
                encoded = Convert.FromBase64String(parts[1]);
            }
            catch
            {
                return new List<ParseResult>();
            }

            var fields = new SshKeyFields(encoded);
            var typeBytes = fields.Next();
            string? type = typeBytes == null ? null : Encoding.UTF8.GetString(typeBytes);
            if (type != parts[0]) return new List<ParseResult>();
            int bits;
            switch (type)
            {
                case "ssh-ed25519":
                    if (fields.Next()?.Length != 32) return new List<ParseResult>();
                    bits = 256;
                    break;
                case "ssh-rsa":
                    var exponent = fields.Next();
                    var modulus = fields.Next();
                    if (!PositiveMpInt(exponent) || !PositiveMpInt(modulus)) return new List<ParseResult>();
                    bits = BitCount(modulus!);
                    break;
                case "ssh-dss":
                    var p = fields.Next();
                    if (!PositiveMpInt(p)) return new List<ParseResult>();
                    for (int i = 0; i < 3; i++)
                    {
                        if (!PositiveMpInt(fields.Next())) return new List<ParseResult>();
                    }
                    bits = BitCount(p!);
                    break;
                case "ecdsa-sha2-nistp256":
                case "ecdsa-sha2-nistp384":
                case "ecdsa-sha2-nistp521":
                    var curveBytes = fields.Next();
                    string curve = curveBytes == null ? "" : Encoding.UTF8.GetString(curveBytes);
                    var point = fields.Next();
                    if (type != $"ecdsa-sha2-{curve}") return new List<ParseResult>();
                    bits = curve switch
                    {
                        "nistp256" => 256,
                        "nistp384" => 384,
                        "nistp521" => 521,
                        _ => 0
                    };
                    if (bits == 0 || point == null || point.Length == 0 || point[0] != 4
                        || point.Length != 1 + 2 * ((bits + 7) / 8))
                    {
                        return new List<ParseResult>();
                    }
                    break;
                default:
                    return new List<ParseResult>();
            }
            if (fields.Offset != fields.Bytes.Length) return new List<ParseResult>();
            string fingerprint = Convert.ToBase64String(SHA256.HashData(encoded)).TrimEnd('=');
            var lines = new List<string>
            {
                $"类型：{type}",
                $"位数：{bits}",
                $"指纹：SHA256:{fingerprint}"
            };
            if (parts.Length == 3) lines.Add($"注释：{parts[2]}");
            return new List<ParseResult> { new ParseResult(Name, content, string.Join("\n", lines)) };
        }

        private static bool PositiveMpInt(byte[]? bytes)
        {
            if (bytes == null || bytes.Length == 0 || bytes[0] >= 128) return false;
            return bytes[0] != 0 || (bytes.Length > 1 && bytes[1] >= 128);
        }

        private static int BitCount(byte[] bytes)
        {
            int first = Array.FindIndex(bytes, value => value != 0);
            if (first < 0) return 0;
            int significant = bytes.Length - first;
            byte value = bytes[first];
            int bitCount = 0;
            while (value > 0)
            {
                bitCount++;
                value >>= 1;
            }
            return (significant - 1) * 8 + bitCount;
        }

        private sealed class SshKeyFields
        {
            public byte[] Bytes { get; }
            public int Offset { get; private set; }

            public SshKeyFields(byte[] bytes)
            {
                Bytes = bytes;
            }

            public byte[]? Next()
            {
                if (Bytes.Length - Offset < 4) return null;
                int count = (Bytes[Offset] << 24) | (Bytes[Offset + 1] << 16) | (Bytes[Offset + 2] << 8) | Bytes[Offset + 3];
                Offset += 4;
                if (count < 0 || count > Bytes.Length - Offset) return null;
                var result = Bytes.AsSpan(Offset, count).ToArray();
                Offset += count;
                return result;
            }
        }
    }

    public sealed class MACAddressParser : IContentParser
    {
        private static readonly Regex Pattern = ParserUtilities.GetRegex(
            @"^(?:[0-9a-fA-F]{2}([:-])(?:[0-9a-fA-F]{2}\1){4}[0-9a-fA-F]{2}|[0-9a-fA-F]{4}(?:\.[0-9a-fA-F]{4}){2}|[0-9a-fA-F]{12})$");

        public string Name => "MAC Address";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            if (ParserUtilities.FullMatch(Pattern, content) == null || content.All(character => char.IsDigit(character)))
            {
                return new List<ParseResult>();
            }
            string hex = new string(content.Where(Uri.IsHexDigit).ToArray()).ToLowerInvariant();
            var bytes = Enumerable.Range(0, 6).Select(index => hex.Substring(index * 2, 2)).ToList();
            byte first = Convert.ToByte(bytes[0], 16);
            string kind = bytes.All(value => value == "ff")
                ? "广播"
                : (first & 1) == 0 ? "单播" : "组播";
            string scope = (first & 2) == 0 ? "全局管理" : "本地管理";
            string output = string.Join("\n", new[]
            {
                $"MAC: {string.Join(":", bytes)}",
                $"MAC (-): {string.Join("-", bytes)}",
                $"类型：{kind}",
                $"管理方式：{scope}",
                $"OUI: {string.Join(":", bytes.Take(3))}"
            });
            return new List<ParseResult> { new ParseResult(Name, content, output) };
        }
    }

    public sealed class VideoDownloadParser : IContentParser
    {
        private static readonly Regex UrlPattern = ParserUtilities.GetRegex(@"https?://[^\s<>""\\]+");

        public string Name => "Video Download";
        public ParserInfo? Info => null;

        public List<ParseResult> Parse(string content, string previousContent = "")
        {
            string? value = ExtractUrl(content);
            if (value == null || !Uri.TryCreate(value, UriKind.Absolute, out var url)
                || string.IsNullOrEmpty(url.Host)
                || url.UserInfo.Length > 0
                || url.AbsolutePath == "/"
                || url.AbsolutePath.Length == 0)
            {
                return new List<ParseResult>();
            }

            string host = url.Host.ToLowerInvariant();
            bool Belongs(string domain) => host == domain || host.EndsWith("." + domain, StringComparison.Ordinal);
            string? platform = null;
            if ((Belongs("x.com") || Belongs("twitter.com")) && url.AbsolutePath.Contains("/status/")) platform = "X / Twitter";
            else if (Belongs("b23.tv") || (Belongs("bilibili.com") && url.AbsolutePath.StartsWith("/video/"))) platform = "哔哩哔哩";
            else if (host == "v.douyin.com" || (Belongs("douyin.com") && url.AbsolutePath.StartsWith("/video/"))) platform = "抖音";
            else if (host is "vm.tiktok.com" or "vt.tiktok.com" || (Belongs("tiktok.com") && url.AbsolutePath.Contains("/video/"))) platform = "TikTok";
            else if (Belongs("youtu.be") || (Belongs("youtube.com") && (url.AbsolutePath.StartsWith("/watch") || url.AbsolutePath.StartsWith("/shorts/")))) platform = "YouTube";
            else if (Belongs("vimeo.com")) platform = "Vimeo";
            else if (new[] { ".mp4", ".webm", ".mov", ".mkv", ".m3u8" }.Contains(Path.GetExtension(url.AbsolutePath).ToLowerInvariant())) platform = "视频直链";
            if (platform == null) return new List<ParseResult>();

            string output = string.Join("\n", new[]
            {
                $"平台：{platform}",
                "画质：最高可用画质",
                "保存目录：~/Downloads"
            });
            return new List<ParseResult> { new ParseResult(Name, content, output) };
        }

        public static string? ExtractUrl(string content)
        {
            var matches = UrlPattern.Matches(content);
            if (matches.Count != 1) return null;
            string value = matches[0].Value.TrimEnd('.', ',', ';', '，', '。', '；', '!', '！', ')', '）', ']', '】');
            return Uri.TryCreate(value, UriKind.Absolute, out _) ? value : null;
        }
    }
}
