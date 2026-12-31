package ai

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Texts are the texts of an entry, in its order, for the tasks that rewrite them in place. What is not text
// inside one is a numbered tag, "<1>bold</1>" or "<2/>", so that a model can move it in the sentence but
// neither see nor change what it stands for.
type Texts struct {
	Texts []TextPart `json:"texts"`
}

// TextPart is one text with its number.
type TextPart struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

const (
	// maxTexts is what fits in an answer of textTokens, whatever the language.
	maxTexts   = 24_000 // bytes
	textTokens = 12_000
)

// Piece is a part of a text: plain when it has no tag, and without text when its tag stands for something
// that is not text, such as a line break.
type Piece struct{ Tag, Text string }

var (
	tag     = regexp.MustCompile(`</?\d+/?>`)
	piece   = regexp.MustCompile(`^(?:<(\d+)/>|<(\d+)>)`)
	errTags = errors.New("the numbered tags of a text are not in pairs")
)

// HasTag tells a text that holds something like a tag of its own, which cannot be told from ours.
func HasTag(text string) bool { return tag.MatchString(text) }

// Pieces reads a text with tags. A tag is not inside another one.
func Pieces(text string) ([]Piece, error) {
	var out []Piece
	for text != "" {
		at := tag.FindStringIndex(text)
		if at == nil {
			return append(out, Piece{Text: text}), nil
		}
		if at[0] > 0 {
			out = append(out, Piece{Text: text[:at[0]]})
			text = text[at[0]:]
		}
		found := piece.FindStringSubmatch(text)
		if found == nil {
			return nil, errTags
		}
		text = text[len(found[0]):]
		if found[1] != "" {
			out = append(out, Piece{Tag: found[1]})
			continue
		}
		inside, after, closed := strings.Cut(text, "</"+found[2]+">")
		if !closed || inside == "" || HasTag(inside) {
			return nil, errTags
		}
		out = append(out, Piece{Tag: found[2], Text: inside})
		text = after
	}
	return out, nil
}

// sameTexts refuses an answer that lost a text or a tag, or made one up.
func sameTexts(material, answer json.RawMessage) error {
	var asked, given Texts
	if json.Unmarshal(material, &asked) != nil || json.Unmarshal(answer, &given) != nil ||
		!slices.EqualFunc(asked.Texts, given.Texts, func(a, b TextPart) bool { return a.ID == b.ID && sameTags(a.Text, b.Text) }) {
		return errAnswer
	}
	return nil
}

func sameTags(a, b string) bool {
	_, broken := Pieces(b)
	return broken == nil && slices.Equal(tagsOf(a), tagsOf(b))
}

func tagsOf(text string) []string {
	found := tag.FindAllString(text, -1)
	slices.Sort(found)
	return found
}
