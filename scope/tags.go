package scope

import (
	"fmt"
	"slices"
	"strings"
)

// ValidateName rejects empty scope names and names containing characters outside
// ASCII letters, digits, underscores, and hyphens ([A-Za-z0-9_-]+).
func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("scope name must not be empty")
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isLetter && !isDigit && c != '_' && c != '-' {
			return fmt.Errorf("invalid scope name %q: must match [A-Za-z0-9_-]+", name)
		}
	}
	return nil
}

// Tags is an immutable set of normalized scope names declared on a single node
// (Carrier or Junction). Its zero value is the empty tag set.
type Tags struct {
	items []string
}

// ParseTags parses a comma-separated scope tag value (for example, "build,log")
// into a normalized, deduplicated Tags set. Surrounding spaces around commas are
// trimmed; empty tag strings, empty segments, and invalid names return an error.
func ParseTags(raw string) (Tags, error) {
	if strings.TrimSpace(raw) == "" {
		return Tags{}, fmt.Errorf("scope tag must not be empty")
	}
	parts := strings.Split(raw, ",")
	seen := make(map[string]struct{}, len(parts))
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		name := strings.TrimSpace(part)
		if err := ValidateName(name); err != nil {
			return Tags{}, fmt.Errorf("scope tag %q: %w", raw, err)
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		items = append(items, name)
	}
	return Tags{items: items}, nil
}

// Has reports whether name is present in t.
func (t Tags) Has(name string) bool {
	return slices.Contains(t.items, name)
}

// Len returns the number of distinct scope names in t.
func (t Tags) Len() int { return len(t.items) }

// IsEmpty reports whether t contains no scope names.
func (t Tags) IsEmpty() bool { return len(t.items) == 0 }

// Values returns a defensive copy of the scope names in t.
func (t Tags) Values() []string {
	return slices.Clone(t.items)
}
