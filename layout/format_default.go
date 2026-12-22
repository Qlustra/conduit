package layout

// DefaultProvider supplies a typed default for an absent cached value.
type DefaultProvider[T any] interface{ Default() T }

// Seeder customizes in-memory initialization of an encountered subject.
type Seeder interface{ Seed(Context) error }

// ContentClearer removes cached content without removing collection membership.
type ContentClearer interface{ ClearContents() }

type defaultSeeder interface {
	hasDefault(subject any) bool
	seedDefault(subject any) bool
}

// HasDefault reports whether subject supplies a typed Default() matching its
// embedded Format, TextTemplate, or Link Handler.
func HasDefault(subject any) bool {
	s, ok := subject.(defaultSeeder)
	return ok && s.hasDefault(subject)
}

// SeedDefault installs a typed default from subject into its embedded Format,
// TextTemplate, or Link cache when that cache is absent.
func SeedDefault(subject any) bool {
	s, ok := subject.(defaultSeeder)
	return ok && s.seedDefault(subject)
}
