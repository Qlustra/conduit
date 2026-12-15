package layout

// MemberEvidence returns last established membership evidence for a cached key.
// The boolean reports membership; DiskUnknown means no evidence was published.
func (s *Slot[T]) MemberEvidence(name string) (MemberEvidence, bool) {
	return memberEvidence(&s.mu, &s.items, &s.members, name)
}

// MemberEvidence returns last established membership evidence for a cached key.
func (s *FileSlot[T]) MemberEvidence(name string) (MemberEvidence, bool) {
	return memberEvidence(&s.mu, &s.items, &s.members, name)
}

// MemberEvidence returns last established membership evidence for a cached key.
func (s *LinkSlot[T]) MemberEvidence(name string) (MemberEvidence, bool) {
	return memberEvidence(&s.mu, &s.items, &s.members, name)
}

// ConduitRefreshMembers prepares membership for deep Refresh; it does not visit members.
func (s *Slot[T]) ConduitRefreshMembers(ctx Context) (RefreshMembersResult, error) {
	return refreshMembers(s.Path(), expectDir, ctx, &s.mu, &s.items, &s.members, s.at)
}

// ConduitRefreshMembers prepares membership for deep Refresh; it does not visit members.
func (s *FileSlot[T]) ConduitRefreshMembers(ctx Context) (RefreshMembersResult, error) {
	return refreshMembers(s.Path(), expectFile, ctx, &s.mu, &s.items, &s.members, s.at)
}

// ConduitRefreshMembers prepares membership for deep Refresh; it does not visit members.
func (s *LinkSlot[T]) ConduitRefreshMembers(ctx Context) (RefreshMembersResult, error) {
	return refreshMembers(s.Path(), expectLink, ctx, &s.mu, &s.items, &s.members, s.at)
}

// ConduitRefreshEligible selects members known to match this slot's kind.
func (s *Slot[T]) ConduitRefreshEligible(name string) bool {
	e, ok := s.MemberEvidence(name)
	return ok && refreshEligible(e, expectDir)
}

// ConduitRefreshEligible selects members known to match this slot's kind.
func (s *FileSlot[T]) ConduitRefreshEligible(name string) bool {
	e, ok := s.MemberEvidence(name)
	return ok && refreshEligible(e, expectFile)
}

// ConduitRefreshEligible selects members known to match this slot's kind.
func (s *LinkSlot[T]) ConduitRefreshEligible(name string) bool {
	e, ok := s.MemberEvidence(name)
	return ok && refreshEligible(e, expectLink)
}
