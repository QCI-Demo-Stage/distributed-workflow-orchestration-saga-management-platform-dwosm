package dsl

import (
	"regexp"
	"strconv"
	"strings"
)

var durationToken = regexp.MustCompile(`^([0-9]+)(ms|s|m|h|d)$`)

// parseDuration converts a DWOSM duration literal to milliseconds for comparison.
func parseDuration(value string) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	parts := strings.Fields(value)
	var total int64
	for _, part := range parts {
		m := durationToken.FindStringSubmatch(part)
		if m == nil {
			return 0, strconv.ErrSyntax
		}
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return 0, err
		}
		switch m[2] {
		case "ms":
			total += n
		case "s":
			total += n * 1000
		case "m":
			total += n * 60 * 1000
		case "h":
			total += n * 60 * 60 * 1000
		case "d":
			total += n * 24 * 60 * 60 * 1000
		}
	}
	return total, nil
}
