package layout

// DefaultProvider supplies a typed default for an absent cached value.
type DefaultProvider[T any] interface{ Default() T }

// Seeder customizes in-memory initialization of an encountered subject.
type Seeder interface{ Seed(Context) error }

// ContentClearer removes cached content without removing collection membership.
type ContentClearer interface{ ClearContents() }
