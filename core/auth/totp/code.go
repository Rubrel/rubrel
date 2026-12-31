package totp

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // G505: RFC 6238's default, the one every authenticator app supports
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const (
	digits = 6
	period = 30 // seconds
	// window is how many steps before and after now are accepted, for a clock that is off or a code typed late.
	window = 1
)

// stepAt is the time step of RFC 6238 at t.
func stepAt(t time.Time) int64 { return t.Unix() / period }

// codeAt is the code of a secret at a time step (RFC 6238 on RFC 4226, HMAC-SHA-1). SHA-1's collisions do not
// weaken an HMAC.
func codeAt(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	_ = binary.Write(mac, binary.BigEndian, step) // a hash never fails to write
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, value%1_000_000)
}

// match returns the step a code belongs to, among those around now. Every candidate is compared, each in
// constant time.
func match(secret []byte, code string, now time.Time) (step int64, ok bool) {
	for s := stepAt(now) - window; s <= stepAt(now)+window; s++ {
		if subtle.ConstantTimeCompare([]byte(codeAt(secret, s)), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok
}

// clean reads a code as apps show it, in groups of digits. It returns "" for what is not one.
func clean(code string) string {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != digits || strings.Trim(code, "0123456789") != "" {
		return ""
	}
	return code
}
