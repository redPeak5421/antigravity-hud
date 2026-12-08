package updater

import (
	"fmt"
	"strconv"
	"strings"
)

// SemVer represents a Semantic Versioning 2.0.0 version identifier.
type SemVer struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
	Build      string
}

// NormalizeVersion trims whitespace and strips an optional leading "v" or "V".
func NormalizeVersion(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) > 1 && (s[0] == 'v' || s[0] == 'V') {
		return s[1:]
	}
	return s
}

// ParseSemVer parses a SemVer 2.0.0 string (with optional leading "v").
func ParseSemVer(raw string) (SemVer, error) {
	s := NormalizeVersion(raw)
	if s == "" {
		return SemVer{}, fmt.Errorf("empty version string")
	}

	var build string
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		build = s[idx+1:]
		s = s[:idx]
		if !isValidDotIdentifiers(build, false) {
			return SemVer{}, fmt.Errorf("invalid build metadata in version %q", raw)
		}
	}

	var prerelease string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		prerelease = s[idx+1:]
		s = s[:idx]
		if !isValidDotIdentifiers(prerelease, true) {
			return SemVer{}, fmt.Errorf("invalid prerelease identifier in version %q", raw)
		}
	}

	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return SemVer{}, fmt.Errorf("invalid semantic version %q (expected MAJOR.MINOR.PATCH)", raw)
	}

	major, err := parseCoreNumber(parts[0])
	if err != nil {
		return SemVer{}, fmt.Errorf("invalid major version in %q: %w", raw, err)
	}
	minor, err := parseCoreNumber(parts[1])
	if err != nil {
		return SemVer{}, fmt.Errorf("invalid minor version in %q: %w", raw, err)
	}
	patch, err := parseCoreNumber(parts[2])
	if err != nil {
		return SemVer{}, fmt.Errorf("invalid patch version in %q: %w", raw, err)
	}

	return SemVer{
		Major:      major,
		Minor:      minor,
		Patch:      patch,
		Prerelease: prerelease,
		Build:      build,
	}, nil
}

// String formats v in canonical SemVer 2.0.0 notation without a leading "v".
func (v SemVer) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Prerelease != "" {
		b.WriteByte('-')
		b.WriteString(v.Prerelease)
	}
	if v.Build != "" {
		b.WriteByte('+')
		b.WriteString(v.Build)
	}
	return b.String()
}

// CompareSemVer compares two SemVer 2.0.0 values per section 11 of the SemVer spec.
// Returns -1 if a < b, 0 if a == b, and +1 if a > b. Build metadata is ignored.
func CompareSemVer(a, b SemVer) int {
	if a.Major != b.Major {
		return compareInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return compareInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return compareInt(a.Patch, b.Patch)
	}

	// Normal release has higher precedence than a pre-release version.
	if a.Prerelease == "" && b.Prerelease == "" {
		return 0
	}
	if a.Prerelease == "" {
		return 1
	}
	if b.Prerelease == "" {
		return -1
	}

	aParts := strings.Split(a.Prerelease, ".")
	bParts := strings.Split(b.Prerelease, ".")
	limit := len(aParts)
	if len(bParts) < limit {
		limit = len(bParts)
	}

	for i := 0; i < limit; i++ {
		if aParts[i] == bParts[i] {
			continue
		}
		aNum, aIsNum := parseDigits(aParts[i])
		bNum, bIsNum := parseDigits(bParts[i])
		switch {
		case aIsNum && bIsNum:
			if aNum != bNum {
				return compareUint64(aNum, bNum)
			}
			// Fallback for arbitrarily huge numeric identifiers beyond uint64.
			if len(aParts[i]) != len(bParts[i]) {
				return compareInt(len(aParts[i]), len(bParts[i]))
			}
			return strings.Compare(aParts[i], bParts[i])
		case aIsNum && !bIsNum:
			// Numeric identifiers always have lower precedence than non-numeric identifiers.
			return -1
		case !aIsNum && bIsNum:
			return 1
		default:
			return strings.Compare(aParts[i], bParts[i])
		}
	}

	return compareInt(len(aParts), len(bParts))
}

// CompareVersionStrings parses two version strings as SemVer 2.0.0 and compares them.
func CompareVersionStrings(a, b string) (int, error) {
	va, err := ParseSemVer(a)
	if err != nil {
		return 0, err
	}
	vb, err := ParseSemVer(b)
	if err != nil {
		return 0, err
	}
	return CompareSemVer(va, vb), nil
}

// NeedsUpdate checks whether targetVersion is newer than either the running binary
// version or the installed plugin.json version (when pluginVersion is non-empty).
func NeedsUpdate(binaryVersion, pluginVersion, targetVersion string) (needs bool, binaryOutdated bool, pluginOutdated bool, err error) {
	target, err := ParseSemVer(targetVersion)
	if err != nil {
		return false, false, false, fmt.Errorf("invalid target version %q: %w", targetVersion, err)
	}
	binVer, err := ParseSemVer(binaryVersion)
	if err != nil {
		return false, false, false, fmt.Errorf("invalid binary version %q: %w", binaryVersion, err)
	}
	if CompareSemVer(binVer, target) < 0 {
		binaryOutdated = true
	}

	if strings.TrimSpace(pluginVersion) != "" {
		plugVer, pErr := ParseSemVer(pluginVersion)
		if pErr != nil {
			// Treat an unparseable/corrupt plugin manifest version as outdated so update repairs it.
			pluginOutdated = true
		} else if CompareSemVer(plugVer, target) < 0 {
			pluginOutdated = true
		}
	}

	return binaryOutdated || pluginOutdated, binaryOutdated, pluginOutdated, nil
}

// EffectiveInstalledVersion returns the lower SemVer between binaryVersion and pluginVersion
// when both are present and valid, or binaryVersion otherwise.
func EffectiveInstalledVersion(binaryVersion, pluginVersion string) string {
	normBin := NormalizeVersion(binaryVersion)
	normPlug := NormalizeVersion(pluginVersion)
	if normPlug == "" {
		return normBin
	}
	binVer, errA := ParseSemVer(normBin)
	plugVer, errB := ParseSemVer(normPlug)
	if errA != nil || errB != nil {
		return normBin
	}
	if CompareSemVer(plugVer, binVer) < 0 {
		return plugVer.String()
	}
	return binVer.String()
}

func parseCoreNumber(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty numeric component")
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, fmt.Errorf("leading zero in numeric component %q", s)
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("non-digit character in %q", s)
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("out-of-range component %q", s)
	}
	return n, nil
}

func isValidDotIdentifiers(s string, rejectNumericLeadingZero bool) bool {
	if s == "" {
		return false
	}
	parts := strings.Split(s, ".")
	for _, p := range parts {
		if p == "" {
			return false
		}
		allDigits := true
		for i := 0; i < len(p); i++ {
			c := p[i]
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '-') {
				return false
			}
			if c < '0' || c > '9' {
				allDigits = false
			}
		}
		if rejectNumericLeadingZero && allDigits && len(p) > 1 && p[0] == '0' {
			return false
		}
	}
	return true
}

func parseDigits(s string) (uint64, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		// Still a numeric identifier even if it overflows uint64.
		return 0, true
	}
	return n, true
}

func compareInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func compareUint64(a, b uint64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
