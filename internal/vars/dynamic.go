package vars

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"time"
)

// IsDynamic reports whether name is a built-in dynamic placeholder (starting with '$').
func IsDynamic(name string) bool {
	switch name {
	case "$timestamp", "$timestampMs", "$isoTimestamp",
		"$date", "$time",
		"$randomInt", "$randomFloat", "$randomPort",
		"$uuid", "$guid",
		"$randomBoolean", "$randomHexColor", "$randomAlphaNumeric",
		"$randomString", "$randomEmail", "$randomPhone",
		"$machineName":
		return true
	default:
		return false
	}
}

// LookupDynamic evaluates a built-in dynamic variable placeholder (including
// JMeter-inspired functions like random strings, dates, ports, and hostnames).
func LookupDynamic(name string) (string, bool) {
	switch name {
	case "$timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "$timestampMs":
		return strconv.FormatInt(time.Now().UnixMilli(), 10), true
	case "$isoTimestamp":
		return time.Now().UTC().Format(time.RFC3339), true
	case "$date":
		return time.Now().UTC().Format("2006-01-02"), true
	case "$time":
		return time.Now().UTC().Format("15:04:05"), true
	case "$randomInt":
		return strconv.Itoa(cryptoIntN(1001)), true
	case "$randomFloat":
		return fmt.Sprintf("%.4f", float64(cryptoIntN(100000))/100.0), true
	case "$randomPort":
		return strconv.Itoa(1024 + cryptoIntN(64511)), true
	case "$uuid", "$guid":
		return NewUUID(), true
	case "$randomBoolean":
		if cryptoIntN(2) == 0 {
			return "false", true
		}
		return "true", true
	case "$randomHexColor":
		var b [3]byte
		_, _ = rand.Read(b[:])
		return fmt.Sprintf("#%02x%02x%02x", b[0], b[1], b[2]), true
	case "$randomAlphaNumeric":
		const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
		return string(alphabet[cryptoIntN(len(alphabet))]), true
	case "$randomString":
		return randomAlnum(12), true
	case "$randomEmail":
		return "user_" + randomAlnum(8) + "@example.com", true
	case "$randomPhone":
		return fmt.Sprintf("1%d%09d", 3+cryptoIntN(7), cryptoIntN(1000000000)), true
	case "$machineName":
		host, err := os.Hostname()
		if err != nil || host == "" {
			return "localhost", true
		}
		return host, true
	default:
		return "", false
	}
}

func randomAlnum(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	out := make([]byte, n)
	for i := range out {
		out[i] = alphabet[cryptoIntN(len(alphabet))]
	}
	return string(out)
}

// NewUUID returns a random RFC 4122 version 4 UUID string.
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func cryptoIntN(n int) int {
	if n <= 1 {
		return 0
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	return int(binary.LittleEndian.Uint32(b[:]) % uint32(n))
}
