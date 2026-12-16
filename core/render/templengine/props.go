package templengine

// The decoders of the generated props: an attr that is missing, null or of another type is the
// default, as in the React engine.

// DecodeString reads a string attr.
func DecodeString(attrs map[string]any, key, def string) string {
	if v, ok := attrs[key].(string); ok {
		return v
	}
	return def
}

// DecodeBool reads a boolean attr.
func DecodeBool(attrs map[string]any, key string, def bool) bool {
	if v, ok := attrs[key].(bool); ok {
		return v
	}
	return def
}

// DecodeInt reads an integer attr; JSON numbers arrive as float64, and only whole ones count.
func DecodeInt(attrs map[string]any, key string, def int) int {
	if v, ok := attrs[key].(float64); ok && v == float64(int(v)) {
		return int(v)
	}
	return def
}

// DecodeFloat reads a number attr.
func DecodeFloat(attrs map[string]any, key string, def float64) float64 {
	if v, ok := attrs[key].(float64); ok {
		return v
	}
	return def
}
