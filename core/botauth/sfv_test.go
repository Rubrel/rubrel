package botauth

import (
	"errors"
	"strings"
	"testing"
)

func TestParseDictionary(t *testing.T) {
	members, err := parseDictionary(`sig1=("@authority" "signature-agent";key="sig1");created=1700000000;keyid="abc";tag="web-bot-auth", sig2=:AQID:, flag, t=tok;q=?0;n=-12`)
	if err != nil || len(members) != 4 {
		t.Fatalf("parse = %+v, %v", members, err)
	}
	first := members[0]
	if first.key != "sig1" || !first.inner || len(first.items) != 2 || first.items[1].params[0].value.str != "sig1" {
		t.Fatalf("the inner list = %+v", first)
	}
	if first.raw != `("@authority" "signature-agent";key="sig1");created=1700000000;keyid="abc";tag="web-bot-auth"` {
		t.Errorf("raw = %q", first.raw)
	}
	if v, ok := paramOf(first.params, "created"); !ok || v.kind != kInteger || v.num != 1700000000 {
		t.Errorf("created = %+v", v)
	}
	if members[1].value.kind != kBytes || string(members[1].value.bytes) != "\x01\x02\x03" {
		t.Errorf("bytes = %+v", members[1].value)
	}
	if !members[2].value.flag || members[2].value.kind != kBoolean || members[2].raw != "" {
		t.Errorf("a member without a value = %+v", members[2])
	}
	last := members[3]
	if last.value.kind != kToken || last.value.str != "tok" || len(last.params) != 2 || last.params[0].value.flag || last.params[1].value.num != -12 {
		t.Errorf("the token = %+v", last)
	}
	if _, ok := paramOf(last.params, "absent"); ok {
		t.Error("paramOf found a parameter that is not there")
	}
}

func TestParseDictionaryEdgeCases(t *testing.T) {
	if all, err := parseDictionary("  "); err != nil || len(all) != 0 {
		t.Errorf("an empty field = %v, %v", all, err)
	}
	if m, err := parseDictionary(`a="x\"y\\z"`); err != nil || m[0].value.str != `x"y\z` {
		t.Errorf("escapes = %v, %v", m, err)
	}
}

func TestParseDictionaryRefuses(t *testing.T) {
	long := strings.Repeat("a", maxHeader+1)
	many := strings.Repeat("a=1,", maxMembers) + "z=1"
	items := "a=(" + strings.Repeat(`"x" `, maxItems) + `"x")`
	params := "a=1" + strings.Repeat(";p=1", maxParams+1)
	for name, in := range map[string]string{
		"too long":             long,
		"too many members":     many,
		"too many items":       items,
		"too many parameters":  params,
		"a duplicate":          "a=1, a=2",
		"no comma":             "a=1 b=2",
		"a trailing comma":     "a=1,",
		"an upper-case key":    "A=1",
		"no key":               "=1",
		"a key past a param":   "a=1;",
		"a decimal":            "a=1.5",
		"a long integer":       "a=1234567890123456",
		"a bare minus":         "a=-",
		"an open string":       `a="x`,
		"a bad escape":         `a="\n"`,
		"an escape at the end": `a="\`,
		"a control character":  "a=\"x\x01\"",
		"an open byte seq":     "a=:AQID",
		"not base64":           "a=:!!!:",
		"a bad boolean":        "a=?2",
		"an open list":         `a=("x"`,
		"no space in a list":   `a=("x""y")`,
		"an empty item":        "a=@",
		"a bad param":          "a=1;;",
		"a bad param value":    "a=1;p=@",
		"a bad list item":      "a=(@)",
		"a bad list param":     `a=("x");@`,
	} {
		if _, err := parseDictionary(in); !errors.Is(err, errSyntax) {
			t.Errorf("%s: parseDictionary(%.40q) error = %v", name, in, err)
		}
	}
}

func TestQuote(t *testing.T) {
	if got := quote(`a"b\c`); got != `"a\"b\\c"` {
		t.Errorf("quote = %s", got)
	}
}

func FuzzParseDictionary(f *testing.F) {
	for _, seed := range []string{
		`sig1=("@authority" "signature-agent";key="sig1");created=1;keyid="a";tag="web-bot-auth"`,
		`sig1=:AQID:`, `sig1="https://a.example";type="directory"`, `a=?1, b=tok;q=-3`, `a=(`, `a="\`, `;;`, ``,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		members, err := parseDictionary(in)
		if err != nil && !errors.Is(err, errSyntax) {
			t.Fatalf("an error that is not a syntax error: %v", err)
		}
		if err == nil && (len(members) > maxMembers || len(in) > maxHeader) {
			t.Fatalf("a field past the limits was read: %d members", len(members))
		}
	})
}
