package utils

import (
	"strings"
	"unicode/utf8"
)

// The PRD's account fields (p.4, FIELDS; WP-13, D-041 Q-3). They apply
// when a value is created or changed: an older account whose ID or name
// breaks them keeps it and still signs in.

// UserIDMaxLen is the longest User ID.
const UserIDMaxLen = 32

// UserIDRuleMessage is shown when a User ID breaks the rule.
const UserIDRuleMessage = "User ID can have at most 32 characters: letters, digits and dashes."

// FullNameMinLen and FullNameMaxLen bound a name, counted in characters
// after trimming.
const (
	FullNameMinLen = 2
	FullNameMaxLen = 100
)

// FullNameRuleMessage is shown when a name is too short or too long.
const FullNameRuleMessage = "Name must be 2 to 100 characters."

// UserIDFits reports whether id is 1 to 32 ASCII letters, digits and
// dashes.
func UserIDFits(id string) bool {
	if id == "" || len(id) > UserIDMaxLen {
		return false
	}
	for _, r := range id {
		ok := r == '-' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return false
		}
	}
	return true
}

// FullNameFits reports whether the trimmed name has 2 to 100 characters.
func FullNameFits(name string) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(name))
	return n >= FullNameMinLen && n <= FullNameMaxLen
}
