package license

import (
	"strings"
)

// NormalizeSPDX cleans raw detector output for storage and display.
func NormalizeSPDX(spdxID, matched string) (string, string) {
	spdxID = cleanToken(spdxID)
	matched = cleanToken(matched)

	if spdxID == "" || isUnknown(spdxID) {
		if matched != "" && !isUnknown(matched) {
			spdxID = matched
		} else {
			spdxID = "NOASSERTION"
		}
	}
	if matched == "" || isUnknown(matched) {
		matched = spdxID
	}
	return spdxID, matched
}

func cleanToken(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(s), "license:") {
		s = strings.TrimSpace(s[len("license:"):])
	}
	return strings.TrimSpace(s)
}

func isUnknown(s string) bool {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "NONE", "UNKNOWN", "NOASSERTION", "LICENSE: NONE", "LICENSE:NONE":
		return true
	default:
		return strings.EqualFold(s, "License:  None") || strings.EqualFold(s, "License: None")
	}
}
