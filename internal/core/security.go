package core

import (
	"context"
	"crypto/dsa"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

var jwtSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func parseJWT(in input) (string, string, bool) {
	token := in.text
	if len(token) > 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", "", false
	}
	header, headerText, ok := jwtObject(parts[0])
	if !ok {
		return "", "", false
	}
	payload, payloadText, ok := jwtObject(parts[1])
	if !ok {
		return "", "", false
	}
	algorithm, _ := header["alg"].(string)
	if algorithm == "" {
		return "", "", false
	}
	if parts[2] == "" {
		if algorithm != "none" {
			return "", "", false
		}
	} else if _, ok := jwtDecode(parts[2]); !ok {
		return "", "", false
	}

	lines := []string{
		in.label("算法", "Algorithm", algorithm),
		in.label("签名", "Signature", in.Tr("未验证（仅解码）", "Not verified (decode only)")),
	}
	for _, claim := range [][3]string{{"iat", "签发时间", "Issued at"}, {"nbf", "生效时间", "Not before"}, {"exp", "到期时间", "Expires at"}} {
		if t, ok := numericDate(payload[claim[0]]); ok {
			lines = append(lines, in.label(claim[1], claim[2], t.Format(utcSecondLayout)))
		}
	}
	if expires, ok := numericDate(payload["exp"]); ok {
		status := in.Tr("尚未到期（未验证声明）", "Not expired (unverified claim)")
		if !expires.After(time.Now()) {
			status = in.Tr("已到期（未验证声明）", "Expired (unverified claim)")
		}
		lines = append(lines, in.label("时间状态", "Time status", status))
	}
	lines = append(lines, "", "Header:", headerText, "", "Payload:", payloadText)
	return joined(lines...), "", true
}

func jwtDecode(text string) ([]byte, bool) {
	if !jwtSegment.MatchString(text) {
		return nil, false
	}
	data, _, ok := decodeBase64(text)
	return data, ok
}

func jwtObject(text string) (object map[string]any, formatted string, ok bool) {
	data, ok := jwtDecode(text)
	if !ok || json.Unmarshal(data, &object) != nil || object == nil {
		return nil, "", false
	}
	formatted, ok = indentJSON(data)
	return object, formatted, ok
}

func numericDate(v any) (time.Time, bool) {
	seconds, ok := v.(float64)
	if !ok || math.Abs(seconds) > 253_402_300_799 { // the year 9999
		return time.Time{}, false
	}
	return unixSeconds(int64(seconds)), true
}

// indentJSON formats JSON with sorted keys, and every number and string as written.
func indentJSON(data []byte) (string, bool) {
	v := jsontext.Value(data).Clone()
	if v.Format(jsontext.WithIndent("  "), jsontext.ReorderRawObjects(true), jsontext.AllowDuplicateNames(true)) != nil {
		return "", false
	}
	return string(v), true
}

func parsePEM(_ context.Context, in input) []Result {
	const begin = "-----BEGIN CERTIFICATE-----"
	rest := in.text
	var results []Result
	for rest != "" {
		// pem.Decode skips text around blocks; anything but certificates means this is not a chain.
		if !strings.HasPrefix(rest, begin) {
			return nil
		}
		block, after := pem.Decode([]byte(rest))
		if block == nil || block.Type != "CERTIFICATE" || !strings.HasSuffix(strings.TrimSpace(rest[:len(rest)-len(after)]), "-----END CERTIFICATE-----") {
			return nil
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil
		}
		results = append(results, Result{Parser: "PEM Certificate", Parsed: describeCertificate(in.Lang, cert)})
		rest = strings.TrimSpace(string(after))
	}
	return results
}

func describeCertificate(l Lang, cert *x509.Certificate) string {
	lines := []string{
		l.label("主体", "Subject", cert.Subject.String()),
		l.label("签发者", "Issuer", cert.Issuer.String()),
		l.label("序列号", "Serial", fmt.Sprintf("%x", cert.SerialNumber)),
		l.label("起始时间", "Not before", cert.NotBefore.UTC().Format(utcSecondLayout)),
		l.label("截止时间", "Not after", cert.NotAfter.UTC().Format(utcSecondLayout)),
	}
	names := append(cert.DNSNames[:len(cert.DNSNames):len(cert.DNSNames)], cert.EmailAddresses...)
	for _, ip := range cert.IPAddresses {
		names = append(names, ip.String())
	}
	for _, uri := range cert.URIs {
		names = append(names, uri.String())
	}
	if len(names) > 0 {
		lines = append(lines, l.label("备用名称", "SAN", strings.Join(names, ", ")))
	}
	if bits := keyBits(cert.PublicKey); bits > 0 {
		lines = append(lines, l.label("公钥位数", "Key bits", fmt.Sprint(bits)))
	}
	return joined(append(lines,
		fmt.Sprintf("SHA-256: %x", sha256.Sum256(cert.Raw)),
		l.label("验证", "Verification", l.Tr("仅解析，未验证信任链", "Parse only; trust chain not verified")),
	)...)
}

func keyBits(key any) int {
	switch k := key.(type) {
	case *rsa.PublicKey:
		return k.N.BitLen()
	case *ecdsa.PublicKey:
		return k.Curve.Params().BitSize
	case *dsa.PublicKey:
		return k.P.BitLen()
	case ed25519.PublicKey:
		return 256
	}
	return 0
}

func parseSSHKey(in input) (string, string, bool) {
	if strings.ContainsAny(in.text, "\r\n") {
		return "", "", false
	}
	key, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(in.text))
	// The leading word must name the type, not options of an authorized_keys line.
	if err != nil || len(options) > 0 || !strings.HasPrefix(in.text, key.Type()) {
		return "", "", false
	}
	switch key.Type() {
	case ssh.KeyAlgoED25519, ssh.KeyAlgoRSA, ssh.InsecureKeyAlgoDSA, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521:
	default:
		return "", "", false
	}
	public, ok := key.(ssh.CryptoPublicKey)
	if !ok {
		return "", "", false
	}
	lines := []string{
		in.label("类型", "Type", key.Type()),
		in.label("位数", "Bits", fmt.Sprint(keyBits(public.CryptoPublicKey()))),
		in.label("指纹", "Fingerprint", ssh.FingerprintSHA256(key)),
	}
	if comment != "" {
		lines = append(lines, in.label("注释", "Comment", comment))
	}
	return joined(lines...), "", true
}
