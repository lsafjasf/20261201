package service

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"learningpath/internal/domain"
	"learningpath/internal/model"
	"learningpath/internal/path"
	"learningpath/internal/store"
)

var (
	ErrConflict = errors.New("path has blocking issues; original order retained")
)

type Service struct {
	store *store.Store
	model *model.Mock
}

func New(s *store.Store) *Service {
	return &Service{store: s, model: model.New()}
}

// GetPath builds the ordered view of a course version for a learner.
func (s *Service) GetPath(courseID, version, learnerID string) (*domain.PathView, error) {
	view := &domain.PathView{CourseID: courseID, Version: version}
	var notFound error
	s.store.Read(func(db *domain.DB) {
		course, ok := db.Courses[courseID]
		if !ok {
			notFound = fmt.Errorf("course %s: %w", courseID, store.ErrNotFound)
			return
		}
		cv, ok := course.Versions[version]
		if !ok {
			notFound = fmt.Errorf("version %s: %w", version, store.ErrNotFound)
			return
		}

		analysis := path.Analyze(db.Materials, cv.MaterialIDs)
		view.OrderedIDs = analysis.OrderedIDs
		view.Issues = analysis.Issues
		view.Conflict = analysis.Conflict

		completions := map[string]domain.Completion{}
		if learner, ok := db.Learners[learnerID]; ok {
			if enr, ok := learner.Enrollments[courseID]; ok {
				completions = enr.Completions
			}
		}

		view.Nodes = s.buildNodes(db, cv.MaterialIDs, analysis, completions)
	})
	if notFound != nil {
		return nil, notFound
	}
	return view, nil
}

func (s *Service) buildNodes(
	db *domain.DB,
	originalIDs []string,
	analysis *path.Analysis,
	completions map[string]domain.Completion,
) []domain.PathNode {
	nodes := make([]domain.PathNode, 0, len(originalIDs))
	for _, refID := range originalIDs {
		effID := analysis.Effective[refID]
		if effID == "" {
			effID = refID
		}
		mat, ok := db.Materials[effID]
		if !ok {
			mat = domain.Material{ID: refID, Title: refID, Status: domain.StatusOffline}
		}

		node := domain.PathNode{
			MaterialID:    refID,
			EffectiveID:   effectiveIfDifferent(refID, effID),
			Title:         mat.Title,
			Type:          mat.Type,
			Status:        string(mat.Status),
			Prerequisites: append([]string(nil), mat.Prerequisites...),
		}
		// completions are keyed by the material id that was finished; after a
		// replacement the node may point at a different effective id.
		completion, done := completions[effID]
		if !done {
			completion, done = completions[refID]
		}
		if done {
			node.Completed = true
			node.CarriedOver = completion.CarriedOver
		}
		if mat.Status == domain.StatusOffline && mat.ReplacementID == "" {
			for _, sug := range s.model.Recommend(mat, db.Materials, 3) {
				node.Suggestions = append(node.Suggestions, sug.MaterialID)
			}
		}
		nodes = append(nodes, node)
	}

	if !analysis.Conflict {
		// present nodes in the computed prerequisite order
		rank := map[string]int{}
		for i, id := range analysis.OrderedIDs {
			rank[id] = i
		}
		sort.SliceStable(nodes, func(i, j int) bool {
			return rank[effectiveOf(nodes[i], analysis)] < rank[effectiveOf(nodes[j], analysis)]
		})
	}
	return nodes
}

func effectiveOf(node domain.PathNode, analysis *path.Analysis) string {
	if eff, ok := analysis.Effective[node.MaterialID]; ok && eff != "" {
		return eff
	}
	return node.MaterialID
}

func effectiveIfDifferent(refID, effID string) string {
	if refID == effID {
		return ""
	}
	return effID
}

// Reorder persists the prerequisite-respecting order. On conflict the original
// path is kept and ErrConflict is returned so the caller can request a human.
func (s *Service) Reorder(courseID, version string) (*domain.PathView, error) {
	view := &domain.PathView{CourseID: courseID, Version: version}
	err := s.store.Update(func(db *domain.DB) error {
		course, ok := db.Courses[courseID]
		if !ok {
			return fmt.Errorf("course %s: %w", courseID, store.ErrNotFound)
		}
		cv, ok := course.Versions[version]
		if !ok {
			return fmt.Errorf("version %s: %w", version, store.ErrNotFound)
		}
		analysis := path.Analyze(db.Materials, cv.MaterialIDs)
		if analysis.Conflict {
			view.OrderedIDs = append([]string(nil), cv.MaterialIDs...)
			view.Issues = analysis.Issues
			view.Conflict = true
			view.Nodes = s.buildNodes(db, cv.MaterialIDs, analysis, nil)
			return ErrConflict
		}

		// persist order using the original referenced ids, re-sequenced
		rank := map[string]int{}
		for i, effID := range analysis.OrderedIDs {
			rank[effID] = i
		}
		reordered := append([]string(nil), cv.MaterialIDs...)
		sort.SliceStable(reordered, func(i, j int) bool {
			return rank[analysis.Effective[reordered[i]]] < rank[analysis.Effective[reordered[j]]]
		})
		cv.MaterialIDs = reordered
		course.Versions[version] = cv
		db.Courses[courseID] = course

		view.OrderedIDs = reordered
		view.Issues = analysis.Issues
		view.Nodes = s.buildNodes(db, reordered, analysis, nil)
		return nil
	})
	return view, err
}

// Delist marks a material offline and records its replacement.
func (s *Service) Delist(materialID, replacementID string) error {
	return s.store.Update(func(db *domain.DB) error {
		mat, ok := db.Materials[materialID]
		if !ok {
			return fmt.Errorf("material %s: %w", materialID, store.ErrNotFound)
		}
		if replacementID != "" {
			if _, ok := db.Materials[replacementID]; !ok {
				return fmt.Errorf("replacement %s: %w", replacementID, store.ErrNotFound)
			}
		}
		mat.Status = domain.StatusOffline
		mat.ReplacementID = replacementID
		mat.UpdatedAt = now()
		db.Materials[materialID] = mat
		return nil
	})
}

// Complete records a finished material; completions are keyed by material id
// so reordering the path never loses them.
func (s *Service) Complete(learnerID, courseID, materialID string) error {
	return s.store.Update(func(db *domain.DB) error {
		learner, ok := db.Learners[learnerID]
		if !ok {
			return fmt.Errorf("learner %s: %w", learnerID, store.ErrNotFound)
		}
		mat, ok := db.Materials[materialID]
		if !ok {
			return fmt.Errorf("material %s: %w", materialID, store.ErrNotFound)
		}
		enr := learner.Enrollments[courseID]
		if enr.Completions == nil {
			enr.Completions = map[string]domain.Completion{}
		}
		enr.CourseID = courseID
		if enr.Version == "" {
			return fmt.Errorf("learner %s is not enrolled in course %s", learnerID, courseID)
		}
		enr.Completions[materialID] = domain.Completion{
			MaterialID:  materialID,
			Title:       mat.Title,
			CompletedAt: now(),
		}
		learner.Enrollments[courseID] = enr
		db.Learners[learnerID] = learner
		return nil
	})
}

// SwitchVersion moves a learner to another course version and carries over
// completions whose materials (or their replacements) still exist.
func (s *Service) SwitchVersion(learnerID, courseID, targetVersion string) (*domain.LearnerEnrollment, error) {
	var result *domain.LearnerEnrollment
	err := s.store.Update(func(db *domain.DB) error {
		course, ok := db.Courses[courseID]
		if !ok {
			return fmt.Errorf("course %s: %w", courseID, store.ErrNotFound)
		}
		if _, ok := course.Versions[targetVersion]; !ok {
			return fmt.Errorf("version %s: %w", targetVersion, store.ErrNotFound)
		}
		learner, ok := db.Learners[learnerID]
		if !ok {
			return fmt.Errorf("learner %s: %w", learnerID, store.ErrNotFound)
		}

		old := learner.Enrollments[courseID]
		carried := map[string]domain.Completion{}
		for id, completion := range old.Completions {
			effective := resolveEffective(db.Materials, id)
			if effective == "" {
				continue
			}
			completion.MaterialID = effective
			completion.CarriedOver = effective != id
			if mat, ok := db.Materials[effective]; ok {
				completion.Title = mat.Title
			}
			carried[effective] = completion
		}

		newEnr := domain.LearnerEnrollment{
			CourseID:    courseID,
			Version:     targetVersion,
			Completions: carried,
		}
		learner.Enrollments[courseID] = newEnr
		db.Learners[learnerID] = learner
		result = &newEnr
		return nil
	})
	return result, err
}

// ReplaceNode is the manual conflict-resolution entry point: a human swaps
// one material id (offline, missing or wrong version) inside a course version.
// Completion records keyed by the old id are preserved and re-evaluated on read.
func (s *Service) ReplaceNode(courseID, version, oldID, newID string) error {
	return s.store.Update(func(db *domain.DB) error {
		course, ok := db.Courses[courseID]
		if !ok {
			return fmt.Errorf("course %s: %w", courseID, store.ErrNotFound)
		}
		cv, ok := course.Versions[version]
		if !ok {
			return fmt.Errorf("version %s: %w", version, store.ErrNotFound)
		}
		if _, ok := db.Materials[newID]; !ok {
			return fmt.Errorf("material %s: %w", newID, store.ErrNotFound)
		}
		replaced := false
		for i, id := range cv.MaterialIDs {
			if id == oldID {
				cv.MaterialIDs[i] = newID
				replaced = true
			}
		}
		if !replaced {
			return fmt.Errorf("material %s not in course version %s", oldID, version)
		}
		course.Versions[version] = cv
		db.Courses[courseID] = course
		return nil
	})
}

// resolveEffective walks replaces/replacement chains to the current material.
func resolveEffective(mats map[string]domain.Material, id string) string {
	visited := map[string]bool{}
	cur := id
	for {
		if visited[cur] {
			return ""
		}
		visited[cur] = true
		mat, ok := mats[cur]
		if !ok {
			return ""
		}
		switch {
		case mat.Status == domain.StatusOffline && mat.ReplacementID != "":
			cur = mat.ReplacementID
		case mat.Replaces != "" && mat.Status == domain.StatusOnline:
			// cur itself may be the newest version; check whether a newer exists
			if newer := findNewer(mats, cur); newer != "" {
				cur = newer
			} else {
				return cur
			}
		default:
			return cur
		}
	}
}

func findNewer(mats map[string]domain.Material, id string) string {
	newest := ""
	for _, mat := range mats {
		if mat.Replaces == id && mat.Status == domain.StatusOnline {
			newest = mat.ID
		}
	}
	return newest
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
