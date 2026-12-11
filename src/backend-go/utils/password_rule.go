package utils

import "unicode"

// PasswordRuleMessage is the PRD's password rule (p.4, FIELDS), in the
// words an admin sees when a typed or imported password breaks it.
const PasswordRuleMessage = "Password needs at least 8 characters, with letters and digits."

// PasswordMinLen is the PRD's shortest password.
const PasswordMinLen = 8

// PasswordFits reports whether p meets the PRD's rule: at least 8
// characters, with at least one letter and one digit. It is applied where
// an admin chooses the password (Add user, the CSV password column).
func PasswordFits(p string) bool {
	var letter, digit bool
	n := 0
	for _, r := range p {
		n++
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	return n >= PasswordMinLen && letter && digit
}
