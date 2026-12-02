package utils

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/idna"
	"golang.org/x/text/unicode/norm"
)

// NormalizeEmail validates an address like pydantic's EmailStr (which uses
// the email-validator package with deliverability checks off) and returns
// the normalized address, or the reason it is invalid. The reasons are
// email-validator's own messages; testdata/email_cases.json holds cases
// captured from the Python backend.
func NormalizeEmail(value string) (normalized, reason string) {
	if utf8.RuneCountInString(value) > 2048 {
		return "", "Length must not exceed 2048 characters"
	}
	if m := prettyEmail.FindStringSubmatch(value); m != nil && m[0] == value {
		value = m[3]
	}
	email := strings.TrimFunc(value, unicode.IsSpace)

	local, domain, quoted, reason := splitEmail(email)
	if reason != "" {
		return "", reason
	}
	local, smtputf8, reason := validateLocalPart(local, quoted)
	if reason != "" {
		return "", reason
	}
	if nfc := norm.NFC.String(local); nfc != local {
		if _, _, r := validateLocalPart(nfc, quoted); r != "" {
			return "", "After Unicode normalization: " + r
		}
		local = nfc
	}
	if quoted {
		return "", "Quoting the part before the @-sign is not allowed here."
	}
	if caseInsensitiveMailboxes[strings.ToLower(local)] && !smtputf8 {
		local = strings.ToLower(local)
	}
	if domain == "" {
		return "", "There must be something after the @-sign."
	}
	if strings.HasPrefix(domain, "[") && strings.HasSuffix(domain, "]") {
		return "", "A bracketed IP address after the @-sign is not allowed here."
	}
	asciiDomain, unicodeDomain, reason := validateDomain(domain)
	if reason != "" {
		return "", reason
	}
	normalized = local + "@" + unicodeDomain
	if !smtputf8 {
		ascii := local + "@" + asciiDomain
		if len(ascii) > 254 {
			if ascii == normalized {
				return "", "The email address is too long " + lengthReason(len(ascii), 254) + "."
			}
			return "", "The email address is too long (when converted to IDNA ASCII)."
		}
	}
	if len(normalized) > 254 {
		if n := utf8.RuneCountInString(normalized); n > 254 {
			return "", "The email address is too long " + lengthReason(n, 254) + "."
		}
		return "", "The email address is too long (when encoded in bytes)."
	}
	return normalized, ""
}

var (
	// pydantic's "Display Name <address>" pattern.
	prettyEmail = regexp.MustCompile(`^\s*(?:((?:[\w!#$%&'*+\-/=?^_` + "`" + `{|}~]+\s+)*[\w!#$%&'*+\-/=?^_` + "`" + `{|}~]+)|"((?:[^"]|\")+)")?\s*<(.+)>\s*$`)

	atext          = `a-zA-Z0-9_!#\$%&'\*\+\-/=\?\^` + "`" + `\{\|\}~`
	dotAtomText    = regexp.MustCompile(`^[` + atext + `]+(?:\.[` + atext + `]+)*$`)
	dotAtomIntl    = regexp.MustCompile(`^[` + atext + `\x{80}-\x{10FFFF}]+(?:\.[` + atext + `\x{80}-\x{10FFFF}]+)*$`)
	atextIntlDot   = regexp.MustCompile(`^[.` + atext + `\x{80}-\x{10FFFF}]$`)
	hostnameChar   = regexp.MustCompile(`^[a-zA-Z0-9\-.\x{80}-\x{10FFFF}]$`)
	hostnameLabel  = `(?:(?:[a-zA-Z0-9][a-zA-Z0-9\-]*)?[a-zA-Z0-9])`
	dotAtomHost    = regexp.MustCompile(`^` + hostnameLabel + `(?:\.` + hostnameLabel + `)*$`)
	endsWithLetter = regexp.MustCompile(`[A-Za-z]$`)

	specialUseDomains        = []string{"arpa", "invalid", "local", "localhost", "onion", "test"}
	caseInsensitiveMailboxes = map[string]bool{
		"info": true, "marketing": true, "sales": true, "support": true, "abuse": true, "noc": true,
		"security": true, "postmaster": true, "hostmaster": true, "usenet": true, "news": true,
		"webmaster": true, "www": true, "uucp": true, "ftp": true,
	}
)

// splitEmail splits at the first @ that is not inside a quoted local part.
func splitEmail(email string) (local, domain string, quoted bool, reason string) {
	inQuote, escaped := false, false
	split := -1
	for i, c := range email {
		if inQuote {
			switch {
			case c == '\\' && !escaped:
				escaped = true
			case c == '"' && !escaped:
				inQuote, escaped = false, false
			default:
				escaped = false
			}
			continue
		}
		if c == '"' {
			inQuote = true
			continue
		}
		if c == '@' {
			split = i
			break
		}
	}
	if split < 0 {
		switch {
		case strings.ContainsRune(email, '＠'):
			return "", "", false, `The email address has the "full-width" at-sign (@) character instead of a regular at-sign.`
		case strings.ContainsRune(email, '﹫'):
			return "", "", false, `The email address has the "small commercial at" character instead of a regular at-sign.`
		}
		return "", "", false, "An email address must have an @-sign."
	}
	local, domain = email[:split], email[split+1:]
	if strings.HasPrefix(local, `"`) {
		var b strings.Builder
		esc := false
		rs := []rune(local)
		for i := 1; i < len(rs); i++ {
			c := rs[i]
			switch {
			case esc:
				b.WriteRune(c)
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				if i != len(rs)-1 {
					var extra []string
					for _, x := range rs[i+1:] {
						extra = append(extra, safeCharDisplay(x))
					}
					return "", "", false, "Extra character(s) found after close quote: " + strings.Join(extra, ", ")
				}
				return b.String(), domain, true, ""
			default:
				b.WriteRune(c)
			}
		}
		return b.String(), domain, true, ""
	}
	return local, domain, false, ""
}

func validateLocalPart(local string, quoted bool) (string, bool, string) {
	if local == "" {
		return "", false, "There must be something before the @-sign."
	}
	if dotAtomText.MatchString(local) {
		return local, false, ""
	}
	if dotAtomIntl.MatchString(local) {
		if r := unsafeChars(local, false); r != "" {
			return "", false, r
		}
		return local, true, ""
	}
	if quoted {
		return local, false, ""
	}
	if bad := badChars(local, func(c rune) bool { return atextIntlDot.MatchString(string(c)) }); bad != "" {
		return "", false, "The email address contains invalid characters before the @-sign: " + bad + "."
	}
	if r := checkDotAtom(local, "An email address cannot start with a %s.",
		"An email address cannot have a %s immediately before the @-sign.", false); r != "" {
		return "", false, r
	}
	return "", false, "The email address contains invalid characters before the @-sign."
}

func validateDomain(domain string) (ascii, unicodeForm, reason string) {
	isHostChar := func(c rune) bool { return hostnameChar.MatchString(string(c)) }
	if bad := badChars(domain, isHostChar); bad != "" {
		return "", "", "The part after the @-sign contains invalid characters: " + bad + "."
	}
	if r := unsafeChars(domain, false); r != "" {
		return "", "", r
	}
	// UTS-46 mapping: case folding, NFC, and the other full stops to ".".
	mapped := norm.NFC.String(strings.ToLower(domain))
	for _, dot := range []string{"。", "．", "｡"} {
		mapped = strings.ReplaceAll(mapped, dot, ".")
	}
	if bad := badChars(mapped, isHostChar); bad != "" {
		return "", "", "The part after the @-sign contains invalid characters after Unicode normalization: " + bad + "."
	}
	if r := checkDotAtom(mapped, "An email address cannot have a %s immediately after the @-sign.",
		"An email address cannot end with a %s.", true); r != "" {
		return "", "", r
	}
	for _, label := range strings.Split(mapped, ".") {
		if len(label) >= 4 && label[2:4] == "--" && !strings.EqualFold(label[:2], "xn") {
			return "", "", "An email address cannot have two letters followed by two dashes immediately after the @-sign or after a period, except Punycode."
		}
	}
	ascii = mapped
	if !dotAtomHost.MatchString(mapped) {
		a, err := idna.Lookup.ToASCII(mapped)
		if err != nil {
			return "", "", fmt.Sprintf("The part after the @-sign is invalid (%v).", err)
		}
		ascii = a
		if !dotAtomHost.MatchString(ascii) {
			return "", "", "The email address contains invalid characters after the @-sign after IDNA encoding."
		}
	}
	if len(ascii) > 253 {
		if ascii == domain {
			return "", "", "The email address is too long after the @-sign " + lengthReason(len(ascii), 253) + "."
		}
		diff := len(ascii) - 253
		return "", "", fmt.Sprintf("The email address is too long after the @-sign (%d byte%s too many after IDNA encoding).", diff, plural(diff))
	}
	for _, label := range strings.Split(ascii, ".") {
		if len(label) > 63 {
			return "", "", "After the @-sign, periods cannot be separated by so many characters " + lengthReason(len(label), 63) + "."
		}
	}
	if !strings.Contains(ascii, ".") {
		return "", "", "The part after the @-sign is not valid. It should have a period."
	}
	if !endsWithLetter.MatchString(ascii) {
		return "", "", "The part after the @-sign is not valid. It is not within a valid top-level domain."
	}
	for _, d := range specialUseDomains {
		if ascii == d || strings.HasSuffix(ascii, "."+d) {
			return "", "", "The part after the @-sign is a special-use or reserved name that cannot be used with email."
		}
	}
	unicodeForm = ascii
	if strings.Contains(ascii, "xn--") {
		u, err := idna.Lookup.ToUnicode(ascii)
		if err != nil {
			return "", "", fmt.Sprintf("The part after the @-sign is not valid IDNA (%v).", err)
		}
		unicodeForm = u
	}
	return ascii, unicodeForm, ""
}

func checkDotAtom(label, startDescr, endDescr string, hostname bool) string {
	switch {
	case strings.HasSuffix(label, "."):
		return fmt.Sprintf(endDescr, "period")
	case strings.HasPrefix(label, "."):
		return fmt.Sprintf(startDescr, "period")
	case strings.Contains(label, ".."):
		return "An email address cannot have two periods in a row."
	}
	if hostname {
		switch {
		case strings.HasSuffix(label, "-"):
			return fmt.Sprintf(endDescr, "hyphen")
		case strings.HasPrefix(label, "-"):
			return fmt.Sprintf(startDescr, "hyphen")
		case strings.Contains(label, ".-") || strings.Contains(label, "-."):
			return "An email address cannot have a period and a hyphen next to each other."
		}
	}
	return ""
}

// badChars lists the characters that fail ok, displayed and sorted the way
// email-validator does.
func badChars(s string, ok func(rune) bool) string {
	set := map[string]bool{}
	for _, c := range s {
		if !ok(c) {
			set[safeCharDisplay(c)] = true
		}
	}
	if len(set) == 0 {
		return ""
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func unsafeChars(s string, allowSpace bool) string {
	return badChars(s, func(c rune) bool {
		switch {
		case c == ' ' && allowSpace:
			return true
		case unicode.IsControl(c), unicode.In(c, unicode.Cf, unicode.Co, unicode.Cs, unicode.Zl, unicode.Zp, unicode.Zs):
			return false
		}
		return true
	})
}

// safeCharDisplay is email-validator's safe_character_display: letters,
// digits, punctuation and symbols in Python repr() quotes, anything else by
// its Unicode name.
func safeCharDisplay(c rune) string {
	if c == '\\' {
		return `"\"`
	}
	if unicode.In(c, unicode.L, unicode.N, unicode.P, unicode.S) {
		return pyReprString(string(c))
	}
	if name, ok := unicodeNames[c]; ok {
		return name
	}
	if c < 0xFFFF {
		return fmt.Sprintf("U+%04X", c)
	}
	return fmt.Sprintf("U+%08X", c)
}

var unicodeNames = map[rune]string{
	' ': "SPACE", '\t': "CHARACTER TABULATION", '\n': "LINE FEED (LF)", '\r': "CARRIAGE RETURN (CR)",
	0xA0: "NO-BREAK SPACE", 0x200B: "ZERO WIDTH SPACE", 0x200C: "ZERO WIDTH NON-JOINER",
	0x200D: "ZERO WIDTH JOINER", 0xFEFF: "ZERO WIDTH NO-BREAK SPACE", 0x2028: "LINE SEPARATOR",
	0x2029: "PARAGRAPH SEPARATOR", 0x3000: "IDEOGRAPHIC SPACE",
}

func lengthReason(n, limit int) string {
	diff := n - limit
	return "(" + strconv.Itoa(diff) + " character" + plural(diff) + " too many)"
}
