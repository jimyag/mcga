package core

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"uuid"
)

// generators answer keywords, so they come before everything that recognizes content.
var generators = []parser{
	keyword("UUID Generator", func(input) (string, string, bool) { return uuid.NewV7().String(), "", true }, "uuid"),
	keyword("Timestamp Generator", func(input) (string, string, bool) {
		return strconv.FormatInt(time.Now().Unix(), 10), "", true
	}, "ts", "timestamp"),
	keyword("Time Generator", func(input) (string, string, bool) {
		return time.Now().UTC().Format(isoLayout), "", true
	}, "time"),
	keyword("ObjectID Generator", func(input) (string, string, bool) {
		id := binary.BigEndian.AppendUint32(nil, uint32(time.Now().Unix()))
		id = append(id, make([]byte, 8)...)
		rand.Read(id[4:])
		return hex.EncodeToString(id), "", true
	}, "objectid", "oid"),
	keyword("Base64 Encode", func(in input) (string, string, bool) {
		return base64.StdEncoding.EncodeToString([]byte(in.previous)), in.previous, in.previous != ""
	}, "b64"),
	keyword("Base64 Decode", func(in input) (string, string, bool) {
		data, variant, ok := decodeBase64(in.previous)
		return string(data), in.label("格式", "Format", variant), ok && isPrintable(string(data))
	}, "db64"),
	local("Password Generator", generatePassword),
}

func keyword(name string, fn func(in input) (string, string, bool), words ...string) parser {
	return local(name, func(in input) (string, string, bool) {
		for _, w := range words {
			if strings.EqualFold(in.text, w) {
				return fn(in)
			}
		}
		return "", "", false
	})
}

var passwordPattern = regexp.MustCompile(`(?i)^pswd(?:\s+(\d{1,3}))?$`)

func generatePassword(in input) (string, string, bool) {
	m := passwordPattern.FindStringSubmatch(in.text)
	if m == nil {
		return "", "", false
	}
	length := 24
	if m[1] != "" {
		n, _ := strconv.Atoi(m[1])
		length = min(max(n, 8), 128)
	}
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*()-_=+"
	password := make([]byte, length)
	for i := range password {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", "", false
		}
		password[i] = alphabet[n.Int64()]
	}
	return string(password), "", true
}
