package i18n

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a minimal semantic-version value used to compare localization
// catalog schema versions. Only the numeric core (major.minor.patch) and an
// optional dot-separated prerelease suffix are modeled; build metadata is
// accepted and ignored for ordering.
type Version struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease string
}

// ParseVersion parses strings such as "1.2.0", "v1.2.0" or "2.0.0-rc.1".
func ParseVersion(raw string) (Version, error) {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "v")
	text = strings.TrimPrefix(text, "V")
	if text == "" {
		return Version{}, fmt.Errorf("i18n: empty version")
	}

	core := text
	if idx := strings.IndexAny(text, "+"); idx >= 0 {
		core = text[:idx]
	}
	prerelease := ""
	if idx := strings.IndexAny(core, "-"); idx >= 0 {
		prerelease = core[idx+1:]
		core = core[:idx]
	}

	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("i18n: invalid version %q: want major.minor.patch", raw)
	}
	numbers := make([]int, 3)
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return Version{}, fmt.Errorf("i18n: invalid version %q: %w", raw, err)
		}
		numbers[i] = value
	}
	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2], Prerelease: prerelease}, nil
}

// String renders the canonical version, including the prerelease suffix.
func (v Version) String() string {
	out := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Prerelease != "" {
		out += "-" + v.Prerelease
	}
	return out
}

// Compare returns -1 if v < other, 0 if equal and +1 if v > other. Numeric
// components compare numerically (so 1.10.0 > 1.9.0). A version without a
// prerelease is greater than the same core with a prerelease.
func (v Version) Compare(other Version) int {
	for _, pair := range [][2]int{
		{v.Major, other.Major},
		{v.Minor, other.Minor},
		{v.Patch, other.Patch},
	} {
		if pair[0] < pair[1] {
			return -1
		}
		if pair[0] > pair[1] {
			return 1
		}
	}
	if v.Prerelease == other.Prerelease {
		return 0
	}
	if v.Prerelease == "" {
		return 1
	}
	if other.Prerelease == "" {
		return -1
	}
	return comparePrerelease(v.Prerelease, other.Prerelease)
}

func comparePrerelease(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		aNum, aErr := strconv.Atoi(aParts[i])
		bNum, bErr := strconv.Atoi(bParts[i])
		switch {
		case aErr == nil && bErr == nil:
			if aNum < bNum {
				return -1
			}
			if aNum > bNum {
				return 1
			}
		case aErr == nil:
			return -1 // numeric identifiers always precede alphanumeric ones
		case bErr == nil:
			return 1
		default:
			if aParts[i] < bParts[i] {
				return -1
			}
			if aParts[i] > bParts[i] {
				return 1
			}
		}
	}
	switch {
	case len(aParts) < len(bParts):
		return -1
	case len(aParts) > len(bParts):
		return 1
	default:
		return 0
	}
}

// Compatible reports whether actual can serve a consumer requiring required:
// the major version must match and actual must not be older than required.
// Prerelease builds are only compatible with the same prerelease core.
func (v Version) Compatible(required Version) bool {
	if v.Major != required.Major {
		return false
	}
	return v.Compare(required) >= 0
}

// MaxVersion returns the greater of a and b.
func MaxVersion(a, b Version) Version {
	if a.Compare(b) >= 0 {
		return a
	}
	return b
}
