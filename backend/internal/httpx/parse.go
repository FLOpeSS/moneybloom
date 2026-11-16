package httpx

import (
	"strconv"
	"strings"
)

// Num parses display-formatted numbers like "$357.54", "+1.27", "-0.36%",
// "3,025,170", "1.2B", "N/A". Returns 0,false when not a number.
// Suffixes K/M/B/T are expanded. Parentheses mean negative: "(1,234)" → -1234.
func Num(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	neg := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		neg = true
		s = s[1 : len(s)-1]
	}
	s = strings.NewReplacer("$", "", ",", "", "%", "", "+", "", " ", "", " ", "").Replace(s)
	if strings.HasPrefix(s, "-") {
		neg = !neg
		s = s[1:]
	}
	mult := 1.0
	if n := len(s); n > 0 {
		switch s[n-1] {
		case 'K', 'k':
			mult, s = 1e3, s[:n-1]
		case 'M', 'm':
			mult, s = 1e6, s[:n-1]
		case 'B', 'b':
			mult, s = 1e9, s[:n-1]
		case 'T', 't':
			mult, s = 1e12, s[:n-1]
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	f *= mult
	if neg {
		f = -f
	}
	return f, true
}

// NumOr0 is Num ignoring the ok flag.
func NumOr0(s string) float64 {
	f, _ := Num(s)
	return f
}

// NumPtr returns nil when s is not a number — for nullable table cells.
func NumPtr(s string) *float64 {
	if f, ok := Num(s); ok {
		return &f
	}
	return nil
}
