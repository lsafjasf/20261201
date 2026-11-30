package main

import (
	"fmt"
	"sort"
	"time"
)

// --- Variants & versions ---

func (s *Store) ListVariants(docID string) []*Variant {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Variant, 0)
	for _, v := range s.variants {
		if v.DocumentID == docID {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

func (s *Store) GetVariant(id string) (*Variant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.variants[id]
	return v, ok
}

// VariantContent returns the variant plus its current version content.
func (s *Store) VariantContent(id string) (*Variant, *Version, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.variants[id]
	if !ok {
		return nil, nil, false
	}
	for _, ver := range s.versions[id] {
		if ver.ID == v.CurrentVerID {
			return v, ver, true
		}
	}
	return v, nil, true
}

// appendVersionLocked creates the next version for a variant; caller holds mu.
func (s *Store) appendVersionLocked(v *Variant, content, note string) *Version {
	vers := s.versions[v.ID]
	ver := &Version{
		ID:        newID("ver"),
		VariantID: v.ID,
		Number:    len(vers) + 1,
		Content:   content,
		Facts:     ExtractFacts(content),
		Note:      note,
		CreatedAt: time.Now(),
	}
	s.versions[v.ID] = append(vers, ver)
	v.CurrentVerID = ver.ID
	v.UpdatedAt = ver.CreatedAt
	return ver
}

// GenerateVariants (re)generates every kind from the source via the mock model.
// Existing variants get a new linked version; missing ones are created.
func (s *Store) GenerateVariants(docID string) ([]*Variant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.documents[docID]
	if !ok {
		return nil, false
	}
	out := make([]*Variant, 0, len(VariantKinds))
	for _, kind := range VariantKinds {
		content := MockGenerate(kind, d)
		v := s.findVariantLocked(docID, kind)
		if v == nil {
			v = &Variant{
				ID:         newID("var"),
				DocumentID: docID,
				Kind:       kind,
				CreatedAt:  time.Now(),
			}
			s.variants[v.ID] = v
		}
		v.SourceVer = d.Version
		s.appendVersionLocked(v, content, "generated")
		v.Stale, v.StaleReason = computeStale(d, v, s.versions[v.ID])
		out = append(out, v)
	}
	return out, true
}

func (s *Store) findVariantLocked(docID, kind string) *Variant {
	for _, v := range s.variants {
		if v.DocumentID == docID && v.Kind == kind {
			return v
		}
	}
	return nil
}

// UpdateVariant applies an independent edit, creating a new linked version.
func (s *Store) UpdateVariant(id, content string) (*Variant, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.variants[id]
	if !ok {
		return nil, false
	}
	s.appendVersionLocked(v, content, "edited")
	if d, ok := s.documents[v.DocumentID]; ok {
		// A manual edit reconciles the variant with the current source;
		// staleness is then decided purely by shared-fact coverage.
		v.SourceVer = d.Version
		v.Stale, v.StaleReason = computeStale(d, v, s.versions[v.ID])
	}
	return v, true
}

// DeleteVariant removes only this variant and its versions.
func (s *Store) DeleteVariant(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.variants[id]; !ok {
		return false
	}
	delete(s.variants, id)
	delete(s.versions, id)
	return true
}

func (s *Store) ListVersions(variantID string) []*Version {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Version, len(s.versions[variantID]))
	copy(out, s.versions[variantID])
	return out
}

// RollbackVariant restores an old version as a new linked version,
// so each variant rolls back independently without touching others.
func (s *Store) RollbackVariant(variantID, versionID string) (*Variant, *Version, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.variants[variantID]
	if !ok {
		return nil, nil, false
	}
	var target *Version
	for _, ver := range s.versions[variantID] {
		if ver.ID == versionID {
			target = ver
			break
		}
	}
	if target == nil {
		return nil, nil, false
	}
	ver := s.appendVersionLocked(v, target.Content,
		fmt.Sprintf("rollback of v%d", target.Number))
	if d, ok := s.documents[v.DocumentID]; ok {
		v.Stale, v.StaleReason = computeStale(d, v, s.versions[v.ID])
	}
	return v, ver, true
}
