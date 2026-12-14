package markdown

import "strings"

// Text escapes a plain string, such as a title, so that it reads as text on one line.
func Text(s string) string {
	return escapeLineStarts(escapeText(strings.Join(strings.FieldsFunc(s, isJSSpace), " ")))
}

// Link writes a link to url labelled with a plain string; an unsafe url leaves the text alone.
func Link(text, url string) string {
	label := escapeText(strings.Join(strings.FieldsFunc(text, isJSSpace), " "))
	if SafeURL(url) == "" {
		return label
	}
	return "[" + label + "](" + destination(url) + ")"
}
