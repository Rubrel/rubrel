package passwords

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

// cost is what one hash takes. It is stored with each hash, so that raising it leaves the hashes made
// before readable: each is made again the next time its password signs in.
type cost struct {
	memory  uint32 // KiB
	passes  uint32
	threads uint8
}

// today takes 50 to 100 ms on a server's core and 32 MiB, more than the 19 MiB and 2 passes OWASP asks for at
// least. Two hashes at a time (hashing) fit in the memory a small server gets (ADR 0058).
var today = cost{memory: 32 * 1024, passes: 2, threads: 1}

const (
	saltBytes = 16
	keyBytes  = 32
)

// The largest cost read back: a damaged row must not take the server's memory.
var most = cost{memory: 256 * 1024, passes: 16, threads: 8}

var errMalformed = errors.New("malformed password hash")

var b64 = base64.RawStdEncoding.Strict()

// derive hashes a password. The same characters typed on two systems may come as different code points:
// they are brought to one form first.
func derive(password string, salt []byte, c cost, length uint32) []byte {
	return argon2.IDKey(norm.NFC.Bytes([]byte(password)), salt, c.passes, c.memory, c.threads, length)
}

// hash returns the hash of a password with today's cost, in the PHC format.
func hash(password string) string {
	salt := make([]byte, saltBytes)
	_, _ = rand.Read(salt) // crypto/rand.Read never fails
	return format(today, salt, derive(password, salt, today, keyBytes))
}

func format(c cost, salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, c.memory, c.passes, c.threads,
		b64.EncodeToString(salt), b64.EncodeToString(key))
}

// parse reads what format writes, and nothing else.
func parse(stored string) (c cost, salt, key []byte, err error) {
	parts := strings.Split(stored, "$")
	if len(parts) != 6 {
		return c, nil, nil, errMalformed
	}
	numbers := strings.Split(parts[3], ",")
	if len(numbers) != 3 {
		return c, nil, nil, errMalformed
	}
	memory, passes, threads := number(numbers[0], "m=", most.memory), number(numbers[1], "t=", most.passes), number(numbers[2], "p=", uint32(most.threads))
	c = cost{memory: memory, passes: passes, threads: uint8(threads)} //nolint:gosec // at most 8
	salt, errSalt := b64.DecodeString(parts[4])
	key, errKey := b64.DecodeString(parts[5])
	if errSalt != nil || errKey != nil || len(salt) < 8 || len(key) < 16 || len(key) > 64 ||
		memory == 0 || passes == 0 || threads == 0 || format(c, salt, key) != stored {
		return cost{}, nil, nil, errMalformed
	}
	return c, salt, key, nil
}

// number reads a parameter from 1 to limit, 0 for anything else.
func number(s, name string, limit uint32) uint32 {
	n, err := strconv.ParseUint(strings.TrimPrefix(s, name), 10, 32)
	if err != nil || n > uint64(limit) {
		return 0
	}
	return uint32(n)
}

// matches says whether password is the one stored was made of, in a time that does not depend on how much of
// it is right, and whether stored was made with another cost than today's.
func matches(password, stored string) (right, old bool, err error) {
	c, salt, key, err := parse(stored)
	if err != nil {
		return false, false, err
	}
	got := derive(password, salt, c, uint32(len(key))) //nolint:gosec // at most 64
	return subtle.ConstantTimeCompare(got, key) == 1, c != today || len(key) != keyBytes, nil
}
