package cluster

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"faqcluster/internal/model"
)

var (
	errGroupNotFound  = errors.New("group not found")
	errQuestionNotIn  = errors.New("question does not belong to the group")
	errNothingToMerge = errors.New("merge needs a target and at least one source group")
	errEmptySplit     = errors.New("split needs at least one question left in each side")
	errEmptyName      = errors.New("name must not be empty")
)

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

// Merge folds the source groups into the target group. The target keeps its
// identity; an optional new name marks the group as manually named.
func (e *Engine) Merge(targetID string, sourceIDs []string, newName string) error {
	if len(sourceIDs) == 0 {
		return errNothingToMerge
	}
	return e.store.Mutate("merge", fmt.Sprintf("合并 %v 到 %s", sourceIDs, targetID), func(st *model.State) error {
		target, ok := st.Groups[targetID]
		if !ok {
			return errGroupNotFound
		}
		for _, sid := range sourceIDs {
			if sid == targetID {
				continue
			}
			src, ok := st.Groups[sid]
			if !ok {
				return fmt.Errorf("%s: %w", sid, errGroupNotFound)
			}
			for _, qid := range src.QuestionIDs {
				st.Questions[qid].GroupID = targetID
				target.QuestionIDs = append(target.QuestionIDs, qid)
			}
			if src.Kind == model.KindTopic {
				target.Kind = model.KindTopic
			}
			delete(st.Groups, sid)
		}
		sort.Strings(target.QuestionIDs)
		if name := strings.TrimSpace(newName); name != "" {
			target.Name = name
			target.NameManual = true
		}
		return nil
	})
}

// Split moves the given questions out of their group into a brand-new group.
// The new group inherits the source kind and gets a suggested or given name.
func (e *Engine) Split(groupID string, questionIDs []string, newName string) (string, error) {
	if len(questionIDs) == 0 {
		return "", errEmptySplit
	}
	var newID string
	err := e.store.Mutate("split", fmt.Sprintf("从 %s 拆出 %d 条", groupID, len(questionIDs)), func(st *model.State) error {
		src, ok := st.Groups[groupID]
		if !ok {
			return errGroupNotFound
		}
		move := map[string]bool{}
		for _, qid := range questionIDs {
			move[qid] = true
		}
		var moved, kept []string
		for _, qid := range src.QuestionIDs {
			if move[qid] {
				moved = append(moved, qid)
			} else {
				kept = append(kept, qid)
			}
		}
		if len(moved) != len(questionIDs) {
			return errQuestionNotIn
		}
		if len(kept) == 0 {
			return errEmptySplit
		}
		src.QuestionIDs = kept

		newID = fmt.Sprintf("g%d", st.NextGroup)
		st.NextGroup++
		var texts []string
		for _, qid := range moved {
			st.Questions[qid].GroupID = newID
			texts = append(texts, st.Questions[qid].Text)
		}
		name := strings.TrimSpace(newName)
		manual := name != ""
		if !manual {
			name = e.model.SuggestName(texts)
		}
		st.Groups[newID] = &model.Group{
			ID:          newID,
			Name:        name,
			Kind:        src.Kind,
			NameManual:  manual,
			QuestionIDs: moved,
			CreatedAt:   nowUTC(),
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return newID, nil
}

// Rename sets a manual group name that future imports will never overwrite.
func (e *Engine) Rename(groupID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errEmptyName
	}
	return e.store.Mutate("rename", fmt.Sprintf("改名 %s 为 %q", groupID, name), func(st *model.State) error {
		g, ok := st.Groups[groupID]
		if !ok {
			return errGroupNotFound
		}
		g.Name = name
		g.NameManual = true
		return nil
	})
}

// Promote turns a candidate group into a confirmed topic.
func (e *Engine) Promote(groupID string) error {
	return e.store.Mutate("promote", fmt.Sprintf("候选组 %s 转正", groupID), func(st *model.State) error {
		g, ok := st.Groups[groupID]
		if !ok {
			return errGroupNotFound
		}
		g.Kind = model.KindTopic
		return nil
	})
}
