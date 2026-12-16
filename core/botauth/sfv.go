package botauth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// A reader of the part of RFC 8941 (Structured Field Values) that HTTP Message Signatures use:
// dictionaries whose members are items or inner lists of items, with parameters. It reads what a
// stranger sends, so it bounds everything: the length of the header, and how many members, items and
// parameters it holds. Decimals are refused: nothing here uses one.
const (
	maxHeader  = 4096
	maxMembers = 8
	maxItems   = 24
	maxParams  = 16
)

var errSyntax = errors.New("botauth: not a structured field")

type kind int

const (
	kString kind = iota
	kToken
	kInteger
	kBytes
	kBoolean
)

// bare is a bare item: a string, token, integer, byte sequence or boolean.
type bare struct {
	kind  kind
	str   string
	num   int64
	bytes []byte
	flag  bool
}

type param struct {
	key   string
	value bare
}

type item struct {
	value  bare
	params []param
}

// member is a dictionary member. Its raw text is kept: a signature covers what was sent, and the
// signature parameters line is the member's own text.
type member struct {
	key string
	// raw is the member's value as written, parameters included.
	raw string
	// inner says the value is an inner list; its items are in items.
	inner  bool
	items  []item
	value  bare
	params []param
}

// paramOf returns a parameter by key.
func paramOf(params []param, key string) (bare, bool) {
	for _, p := range params {
		if p.key == key {
			return p.value, true
		}
	}
	return bare{}, false
}

type reader struct {
	s string
	i int
}

func (r *reader) eof() bool { return r.i >= len(r.s) }

func (r *reader) peek() byte {
	if r.eof() {
		return 0
	}
	return r.s[r.i]
}

func (r *reader) skipSpaces() {
	for !r.eof() && r.s[r.i] == ' ' {
		r.i++
	}
}

func (r *reader) skipOWS() {
	for !r.eof() && (r.s[r.i] == ' ' || r.s[r.i] == '\t') {
		r.i++
	}
}

func fail(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errSyntax, fmt.Sprintf(format, args...))
}

// parseDictionary reads a dictionary field.
func parseDictionary(s string) ([]member, error) {
	if len(s) > maxHeader {
		return nil, fail("longer than %d bytes", maxHeader)
	}
	r := &reader{s: strings.Trim(s, " \t")}
	var out []member
	for !r.eof() {
		m, err := r.member()
		if err == nil {
			out, err = add(out, m)
		}
		if err != nil {
			return nil, err
		}
		more, err := r.separator()
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
	}
	return out, nil
}

// add appends a member, within the limits and without a repeated key.
func add(out []member, m member) ([]member, error) {
	for _, other := range out {
		if other.key == m.key {
			return nil, fail("the member %q twice", m.key)
		}
	}
	if out = append(out, m); len(out) > maxMembers {
		return nil, fail("more than %d members", maxMembers)
	}
	return out, nil
}

// separator reads the comma between two members, and says whether another member follows.
func (r *reader) separator() (bool, error) {
	r.skipOWS()
	if r.eof() {
		return false, nil
	}
	if r.peek() != ',' {
		return false, fail("a comma is missing")
	}
	r.i++
	r.skipOWS()
	if r.eof() {
		return false, fail("a trailing comma")
	}
	return true, nil
}

func (r *reader) member() (member, error) {
	key, err := r.key()
	if err != nil {
		return member{}, err
	}
	m := member{key: key}
	if r.peek() != '=' {
		// A member without a value is the boolean true, and may have parameters.
		start := r.i
		m.value = bare{kind: kBoolean, flag: true}
		if m.params, err = r.params(); err != nil {
			return member{}, err
		}
		m.raw = r.s[start:r.i]
		return m, nil
	}
	r.i++
	start := r.i
	if r.peek() == '(' {
		m.inner = true
		m.items, m.params, err = r.innerList()
	} else {
		var it item
		if it, err = r.item(); err == nil {
			m.value, m.params = it.value, it.params
		}
	}
	m.raw = r.s[start:r.i]
	return m, err
}

func (r *reader) innerList() ([]item, []param, error) {
	r.i++ // the parenthesis
	var items []item
	for {
		r.skipSpaces()
		if r.eof() {
			return nil, nil, fail("an inner list is not closed")
		}
		if r.peek() == ')' {
			r.i++
			break
		}
		it, err := r.item()
		if err != nil {
			return nil, nil, err
		}
		if items = append(items, it); len(items) > maxItems {
			return nil, nil, fail("more than %d items in a list", maxItems)
		}
		if c := r.peek(); c != ' ' && c != ')' {
			return nil, nil, fail("items must be separated by a space")
		}
	}
	params, err := r.params()
	return items, params, err
}

func (r *reader) item() (item, error) {
	v, err := r.bare()
	if err != nil {
		return item{}, err
	}
	params, err := r.params()
	return item{value: v, params: params}, err
}

func (r *reader) params() ([]param, error) {
	var out []param
	for r.peek() == ';' {
		r.i++
		r.skipSpaces()
		key, err := r.key()
		if err != nil {
			return nil, err
		}
		v := bare{kind: kBoolean, flag: true}
		if r.peek() == '=' {
			r.i++
			if v, err = r.bare(); err != nil {
				return nil, err
			}
		}
		if out = append(out, param{key, v}); len(out) > maxParams {
			return nil, fail("more than %d parameters", maxParams)
		}
	}
	return out, nil
}

func (r *reader) key() (string, error) {
	start := r.i
	for !r.eof() {
		c := r.s[r.i]
		first := r.i == start
		switch {
		case c >= 'a' && c <= 'z', c == '*':
		case !first && (c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'):
		default:
			if first {
				return "", fail("a key must start with a lowercase letter or *")
			}
			return r.s[start:r.i], nil
		}
		r.i++
	}
	if r.i == start {
		return "", fail("a key is missing")
	}
	return r.s[start:r.i], nil
}

func (r *reader) bare() (bare, error) {
	switch c := r.peek(); {
	case c == '"':
		return r.str()
	case c == ':':
		return r.bytes()
	case c == '?':
		r.i++
		switch r.peek() {
		case '0', '1':
			r.i++
			return bare{kind: kBoolean, flag: r.s[r.i-1] == '1'}, nil
		}
		return bare{}, fail("a boolean is ?0 or ?1")
	case c == '-' || (c >= '0' && c <= '9'):
		return r.integer()
	case c == '*' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'):
		return r.token(), nil
	}
	return bare{}, fail("an item is expected")
}

func (r *reader) str() (bare, error) {
	r.i++
	var b strings.Builder
	for !r.eof() {
		c := r.s[r.i]
		r.i++
		switch {
		case c == '\\':
			if r.eof() || (r.peek() != '"' && r.peek() != '\\') {
				return bare{}, fail("an invalid escape in a string")
			}
			b.WriteByte(r.s[r.i])
			r.i++
		case c == '"':
			return bare{kind: kString, str: b.String()}, nil
		case c < 0x20 || c > 0x7e:
			return bare{}, fail("a character a string cannot hold")
		default:
			b.WriteByte(c)
		}
	}
	return bare{}, fail("a string is not closed")
}

func (r *reader) bytes() (bare, error) {
	r.i++
	end := strings.IndexByte(r.s[r.i:], ':')
	if end < 0 {
		return bare{}, fail("a byte sequence is not closed")
	}
	raw, err := base64.StdEncoding.DecodeString(r.s[r.i : r.i+end])
	if err != nil {
		return bare{}, fail("a byte sequence is not base64")
	}
	r.i += end + 1
	return bare{kind: kBytes, bytes: raw}, nil
}

func (r *reader) integer() (bare, error) {
	start := r.i
	if r.peek() == '-' {
		r.i++
	}
	digits := r.i
	for !r.eof() && r.s[r.i] >= '0' && r.s[r.i] <= '9' {
		r.i++
	}
	if r.i == digits || r.i-digits > 15 || r.peek() == '.' {
		return bare{}, fail("an integer of 1 to 15 digits is expected")
	}
	n, _ := strconv.ParseInt(r.s[start:r.i], 10, 64) // at most 15 digits
	return bare{kind: kInteger, num: n}, nil
}

func (r *reader) token() bare {
	start := r.i
	for !r.eof() && (strings.IndexByte("!#$%&'*+-.^_`|~:/", r.s[r.i]) >= 0 ||
		r.s[r.i] >= '0' && r.s[r.i] <= '9' || r.s[r.i] >= 'a' && r.s[r.i] <= 'z' || r.s[r.i] >= 'A' && r.s[r.i] <= 'Z') {
		r.i++
	}
	return bare{kind: kToken, str: r.s[start:r.i]}
}

// quote writes a string the way a structured field does.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
