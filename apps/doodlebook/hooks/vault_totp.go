package hooks

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

// GenerateTOTP computes a 6-digit RFC 6238 HMAC-SHA1 TOTP code (30s step) and
// returns the seconds remaining in the current window.
func GenerateTOTP(secret string, t time.Time) (string, int, error) {
	norm := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(secret)))
	if norm == "" {
		return "", 0, errors.New("empty TOTP secret")
	}
	if rem := len(norm) % 8; rem != 0 {
		norm += strings.Repeat("=", 8-rem)
	}
	key, err := base32.StdEncoding.DecodeString(norm)
	if err != nil {
		return "", 0, fmt.Errorf("invalid base32 TOTP secret: %w", err)
	}

	unix := t.Unix()
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(unix/30))

	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	bin := int(sum[offset]&0x7f)<<24 |
		int(sum[offset+1])<<16 |
		int(sum[offset+2])<<8 |
		int(sum[offset+3])

	remaining := 30 - int(unix%30)
	return fmt.Sprintf("%06d", bin%1000000), remaining, nil
}
