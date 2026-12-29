package logic

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	taskCodePrefixLength   = 3
	fallbackTaskCodePrefix = "TSK"
)

var (
	taskCodePattern = regexp.MustCompile(`^([A-Za-z0-9]+)-([0-9]{1,9})$`)

	latinFolder = strings.NewReplacer(
		"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A", "Å", "A",
		"É", "E", "È", "E", "Ê", "E", "Ë", "E",
		"Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
		"Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
		"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
		"Ç", "C", "Ñ", "N",
	)
)

// TaskCodePrefix derives the code prefix of a project from its name: "Feitin Dev" is FED,
// "Mercado" is MER and "Casa de Praia" is CDP. The store adds a number when it is already taken.
func TaskCodePrefix(projectName string) string {
	words := strings.FieldsFunc(latinFolder.Replace(strings.ToUpper(projectName)), func(r rune) bool {
		return r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	switch len(words) {
	case 0:
		return fallbackTaskCodePrefix
	case 1:
		return firstBytes(words[0], taskCodePrefixLength)
	case 2:
		return firstBytes(words[0], taskCodePrefixLength-1) + words[1][:1]
	default:
		return words[0][:1] + words[1][:1] + words[2][:1]
	}
}

// MaybeNormalizeTaskCode returns the stored form of a typed code ("fed-1" is FED-01),
// or nil when raw does not look like one.
func MaybeNormalizeTaskCode(raw string) *string {
	match := taskCodePattern.FindStringSubmatch(strings.TrimSpace(raw))
	if match == nil {
		return nil
	}
	// The pattern allows at most nine digits, which always fit.
	number, _ := strconv.Atoi(match[2])
	code := fmt.Sprintf("%s-%02d", strings.ToUpper(match[1]), number)
	return &code
}

// firstBytes requires ASCII input.
func firstBytes(word string, n int) string {
	return word[:min(n, len(word))]
}
