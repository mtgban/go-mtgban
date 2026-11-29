package matcher

import "strconv"

// LinkID returns the id identifiers[name] spells when it is a positive
// decimal with no sign, space or leading zero, and link otherwise.
func LinkID(identifiers map[string]string, name string, link int) int {
	v := identifiers[name]
	if v == "" || v[0] == '0' {
		return link
	}
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return link
		}
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return link
	}
	return n
}

// LinkString returns identifiers[name] when it is not empty, else link.
func LinkString(identifiers map[string]string, name, link string) string {
	if v := identifiers[name]; v != "" {
		return v
	}
	return link
}
