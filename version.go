package phpdiscover

import (
	"regexp"
	"strconv"
	"strings"
)

const base10 = 10

// Version is a parsed PHP version like 8.2.3.
type Version struct {
	Major int
	Minor int
	Patch int

	// Extra contains an optional suffix reported by PHP,
	// e.g. "-1ubuntu2.14" for Debian packaged PHP or "RC4" for release candidates.
	Extra string
}

// String returns the version as a string, e.g. "8.2.3" or "8.1.2-1ubuntu2.14".
func (v Version) String() string {
	var buf [64]byte

	b := strconv.AppendInt(buf[:0], int64(v.Major), base10)
	b = append(b, '.')
	b = strconv.AppendInt(b, int64(v.Minor), base10)
	b = append(b, '.')
	b = strconv.AppendInt(b, int64(v.Patch), base10)

	if v.Extra != "" {
		b = append(b, v.Extra...)
	}

	return string(b)
}

// Compare returns -1, 0 or 1 depending on whether v is less than, equal to
// or greater than o. Extra suffixes are ignored for comparison.
func (v Version) Compare(o Version) int {
	switch {
	case v.Major < o.Major:
		return -1
	case v.Major > o.Major:
		return 1
	case v.Minor < o.Minor:
		return -1
	case v.Minor > o.Minor:
		return 1
	case v.Patch < o.Patch:
		return -1
	case v.Patch > o.Patch:
		return 1
	}

	return 0
}

var versionRe = regexp.MustCompile(`PHP\s+(\d+)\.(\d+)\.(\d+)([^\s]*)`)

// parseVersion extracts a Version from `php --version` output.
func parseVersion(output string) (Version, bool) {
	if v, ok := parseFastVersion(output); ok {
		return v, true
	}

	return versionReFallback(output)
}

func parseFastVersion(output string) (Version, bool) {
	_, s, ok := strings.Cut(output, "PHP ")
	if !ok {
		return Version{}, false
	}

	major, n1 := parseDigits(s)
	if n1 == 0 || n1 >= len(s) || s[n1] != '.' {
		return Version{}, false
	}

	s = s[n1+1:]

	minor, n2 := parseDigits(s)
	if n2 == 0 || n2 >= len(s) || s[n2] != '.' {
		return Version{}, false
	}

	s = s[n2+1:]

	patch, n3 := parseDigits(s)
	if n3 == 0 {
		return Version{}, false
	}

	extra := parseExtra(s[n3:])

	return Version{Major: major, Minor: minor, Patch: patch, Extra: extra}, true
}

func parseExtra(rest string) string {
	extraEnd := 0

	for extraEnd < len(rest) {
		ch := rest[extraEnd]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '(' {
			break
		}

		extraEnd++
	}

	return rest[:extraEnd]
}

func parseDigits(s string) (int, int) {
	val := 0
	i := 0

	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		val = val*base10 + int(s[i]-'0')
		i++
	}

	return val, i
}

func versionReFallback(output string) (Version, bool) {
	m := versionRe.FindStringSubmatch(output)
	if m == nil {
		return Version{}, false
	}

	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])

	return Version{Major: major, Minor: minor, Patch: patch, Extra: m[4]}, true
}
