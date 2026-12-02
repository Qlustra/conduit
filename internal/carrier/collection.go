package carrier

// Collection is the integration surface for visiting cached members.
type Collection interface {
	ConduitCachedMembers(func(name string, address any) error) error
}
