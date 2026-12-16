package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// The headers of a request. Rubrel-Delivery is the same on every attempt of an event, so a receiver
// that saw it can ignore the repeat; Rubrel-Signature changes with each attempt.
const (
	SignatureHeader = "Rubrel-Signature"
	DeliveryHeader  = "Rubrel-Delivery"
	EventHeader     = "Rubrel-Event"
	AttemptHeader   = "Rubrel-Attempt"
)

// Tolerance is how old a signature may be for a receiver to accept it. A request captured on the way
// and sent again later fails the check; one sent again at once is told apart by Rubrel-Delivery.
const Tolerance = 5 * time.Minute

// Sign returns the value of Rubrel-Signature for a body sent at t: "t=<unix seconds>,v1=<hex>", where
// v1 is the HMAC-SHA256, keyed with the secret, of "<unix seconds>.<body>". The time is signed with
// the body, so it cannot be changed to make an old request look new.
func Sign(secret string, t time.Time, body []byte) string {
	stamp := strconv.FormatInt(t.Unix(), 10)
	return "t=" + stamp + ",v1=" + hex.EncodeToString(mac(secret, stamp, body))
}

func mac(secret, stamp string, body []byte) []byte {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(stamp + "."))
	h.Write(body)
	return h.Sum(nil)
}

// Reasons Verify refuses a request.
var (
	ErrSignatureFormat   = errors.New("the signature header is not t=<time>,v1=<hex>")
	ErrSignatureMismatch = errors.New("the signature does not match the body")
	ErrSignatureStale    = errors.New("the signature is too old, or from the future")
)

// Verify checks a Rubrel-Signature header against the body as it was received, at time now, accepting
// a signature at most tolerance old (Tolerance is a good choice). Receivers written in Go can use it;
// the scheme is simple enough to write in any language.
func Verify(secret, header string, body []byte, now time.Time, tolerance time.Duration) error {
	var stamp string
	var sums [][]byte
	for _, part := range strings.Split(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "t":
			stamp = value
		case "v1":
			if sum, err := hex.DecodeString(value); err == nil {
				sums = append(sums, sum)
			}
		}
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || len(sums) == 0 {
		return ErrSignatureFormat
	}
	want := mac(secret, stamp, body)
	matched := false
	for _, sum := range sums {
		matched = hmac.Equal(sum, want) || matched // no early exit: the time taken says nothing
	}
	if !matched {
		return ErrSignatureMismatch
	}
	if age := now.Sub(time.Unix(seconds, 0)); age > tolerance || age < -tolerance {
		return ErrSignatureStale
	}
	return nil
}
