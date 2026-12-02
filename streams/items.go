package streams

// UnmarshalItems returns a JSON-LD items value as a slice: a list of any type as it is, and any
// other value as a list of one. It returns FALSE for nil, which holds no items.
func UnmarshalItems(data any) ([]any, bool) {

	if data == nil {
		return nil, false
	}

	// The list that a JSON decoder makes is returned as it is, and not copied
	if result, isList := data.([]any); isList {
		return result, true
	}

	// A database driver returns a named slice type, which reads as a list too
	if result, isList := reflectList(data); isList {
		return result, true
	}

	// One item, written without a list around it
	return []any{data}, true
}
