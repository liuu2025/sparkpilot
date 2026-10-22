package application

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrHubCodeRequired = errors.New("未能从内容中确定卡密，请只粘贴完整卡密")
	ErrHubCodeTooLong  = errors.New("卡密长度不能超过100字节，请只粘贴完整卡密")
	hubMessagePattern  = regexp.MustCompile(`(?i)SH\s*-\s*[A-Z2-7]{6}\s*-\s*[A-Z2-7]{6}\s*-\s*[A-Z2-7]{6}\s*-\s*[A-Z2-7]{6}`)
	hubCompactPattern  = regexp.MustCompile(`^SH[A-Z2-7]{24}$`)
	hubLabelPattern    = regexp.MustCompile(`^卡密[\t ]*[:：][\t ]*(.*)$`)
)

// NormalizeHubCode extracts one unambiguous card before any durable request or
// remote call. Format recognition is an input convenience, not hub validation.
func NormalizeHubCode(text string) (string, error) {
	if !utf8.ValidString(text) {
		return "", ErrHubCodeRequired
	}
	if utf8.RuneCountInString(text) > 4096 {
		return "", ErrRedemptionTooLong
	}
	text = strings.NewReplacer("‐", "-", "‑", "-", "‒", "-", "–", "-", "—", "-", "―", "-", "−", "-", "－", "-").Replace(text)
	codes := map[string]bool{}
	for _, match := range hubMessagePattern.FindAllStringIndex(text, -1) {
		if !hubCodeBounded(text, match[0], match[1]) {
			continue
		}
		code, err := normalizeHubCandidate(text[match[0]:match[1]])
		if err == nil {
			codes[code] = true
		}
	}
	var labelError error
	for _, line := range strings.Split(text, "\n") {
		match := hubLabelPattern.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		// A current-format card may be followed by explanatory prose on the
		// same line. It has already been collected with its complete boundary.
		known := false
		for _, span := range hubMessagePattern.FindAllStringIndex(match[1], -1) {
			known = known || hubCodeBounded(match[1], span[0], span[1])
		}
		if known {
			continue
		}
		code, err := normalizeHubCandidate(match[1])
		if err != nil {
			labelError = err
			continue
		}
		codes[code] = true
	}
	if len(codes) > 1 {
		return "", ErrMultipleCodes
	}
	if labelError != nil {
		return "", labelError
	}
	for code := range codes {
		return code, nil
	}
	// Unknown standalone formats still reach preview. Never concatenate prose
	// or independent lines into a speculative card value.
	return normalizeHubCandidate(text)
}

func hubCodeBounded(text string, start, end int) bool {
	continuation := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || strings.ContainsRune("_-/+=.@~%$&#", r)
	}
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:start])
		if continuation(r) {
			return false
		}
	}
	if end < len(text) {
		r, _ := utf8.DecodeRuneInString(text[end:])
		if continuation(r) {
			return false
		}
	}
	return true
}

func normalizeHubCandidate(text string) (string, error) {
	text = strings.TrimSpace(text)
	if strings.Contains(text, "://") {
		return "", ErrHubCodeRequired
	}
	spaced, hasLetterOrDigit := false, false
	var invalid bool
	code := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			spaced = true
			return -1
		}
		if r == '-' {
			return -1
		}
		if r < '!' || r > '~' || strings.ContainsRune("\"'`\\<>{}[](),;", r) {
			invalid = true
		}
		hasLetterOrDigit = hasLetterOrDigit || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		return unicode.ToUpper(r)
	}, text)
	if invalid || !hasLetterOrDigit || (spaced && !hubCompactPattern.MatchString(code)) {
		return "", ErrHubCodeRequired
	}
	if len(code) > 100 {
		return "", ErrHubCodeTooLong
	}
	return code, nil
}
