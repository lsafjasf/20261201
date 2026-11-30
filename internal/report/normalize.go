package report

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var citationPattern = regexp.MustCompile(`\[(\d+(?:\s*[,，]\s*\d+)*)\]`)

type citation struct {
	start int
	end   int
	nums  []int
}

func citations(text string) []citation {
	matches := citationPattern.FindAllStringSubmatchIndex(text, -1)
	result := make([]citation, 0, len(matches))
	for _, match := range matches {
		raw := text[match[2]:match[3]]
		parts := strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == '，' || r == ' ' || r == '\t'
		})
		nums := make([]int, 0, len(parts))
		for _, part := range parts {
			n, err := strconv.Atoi(part)
			if err == nil && n > 0 {
				nums = append(nums, n)
			}
		}
		if len(nums) > 0 {
			result = append(result, citation{start: match[0], end: match[1], nums: nums})
		}
	}
	return result
}

func sourceIsMissing(s Source) bool {
	title := strings.TrimSpace(s.Title)
	if strings.TrimSpace(s.URL) != "" {
		return false
	}
	if strings.TrimSpace(title) == "" {
		return true
	}
	return s.Missing && (title == MissingTitle || title == "⚠️ "+MissingTitle)
}

// Normalize makes citation numbers, paragraph text, and source records agree.
// Numbers follow first appearance in the report body. Unreferenced sources are
// removed, and references without source data receive a visible placeholder.
func Normalize(r *Report) {
	if r == nil {
		return
	}

	grouped := make(map[int][]Source)
	usedIDs := make(map[string]bool)
	for i, src := range r.Sources {
		if strings.TrimSpace(src.ID) == "" || usedIDs[src.ID] {
			src.ID = NewID("src")
		}
		usedIDs[src.ID] = true
		number := src.Number
		if number <= 0 {
			number = i + 1
		}
		src.Number = number
		grouped[number] = append(grouped[number], src)
	}

	order := make([]int, 0)
	seen := make(map[int]bool)
	oldToNew := make(map[int]int)
	for _, paragraph := range r.Paragraphs {
		for _, cite := range citations(paragraph.Text) {
			for _, number := range cite.nums {
				if seen[number] {
					continue
				}
				seen[number] = true
				order = append(order, number)
				oldToNew[number] = len(order)
			}
		}
	}

	for i := range r.Paragraphs {
		r.Paragraphs[i].Text = rewriteCitations(r.Paragraphs[i].Text, oldToNew)
	}

	sources := make([]Source, 0, len(order))
	for _, oldNumber := range order {
		newNumber := oldToNew[oldNumber]
		records := grouped[oldNumber]
		if len(records) == 0 {
			sources = append(sources, Source{
				ID:      NewID("src"),
				Number:  newNumber,
				Title:   MissingTitle,
				Missing: true,
			})
			continue
		}

		chosen := chooseSource(records)
		chosen.Number = newNumber
		if sourceIsMissing(chosen) {
			chosen.Title = MissingTitle
			chosen.Missing = true
		} else {
			chosen.Missing = false
		}
		sources = append(sources, chosen)
	}
	r.Sources = sources
}

func chooseSource(records []Source) Source {
	chosen := records[0]
	for _, candidate := range records[1:] {
		fillMissingFields(&chosen, candidate)
	}
	if sourceIsMissing(chosen) {
		for _, candidate := range records {
			if !sourceIsMissing(candidate) {
				chosen = candidate
				break
			}
		}
	}
	return chosen
}

func fillMissingFields(dst *Source, src Source) {
	if strings.TrimSpace(dst.Title) == "" || dst.Title == MissingTitle {
		dst.Title = src.Title
	}
	if dst.URL == "" {
		dst.URL = src.URL
	}
	if dst.Author == "" {
		dst.Author = src.Author
	}
	if dst.Publisher == "" {
		dst.Publisher = src.Publisher
	}
	if dst.PublishedAt == "" {
		dst.PublishedAt = src.PublishedAt
	}
	if dst.AccessedAt == "" {
		dst.AccessedAt = src.AccessedAt
	}
	if dst.Note == "" {
		dst.Note = src.Note
	}
}

func rewriteCitations(text string, mapping map[int]int) string {
	matches := citations(text)
	if len(matches) == 0 {
		return text
	}

	var out strings.Builder
	lastEnd := 0
	previous := ""
	for _, cite := range matches {
		pending := text[lastEnd:cite.start]
		seen := make(map[int]bool)
		nums := make([]int, 0, len(cite.nums))
		for _, oldNumber := range cite.nums {
			newNumber, ok := mapping[oldNumber]
			if !ok || seen[newNumber] {
				continue
			}
			seen[newNumber] = true
			nums = append(nums, newNumber)
		}
		if len(nums) == 0 {
			out.WriteString(pending)
			out.WriteString(text[cite.start:cite.end])
			lastEnd = cite.end
			previous = ""
			continue
		}

		var token strings.Builder
		for _, number := range nums {
			fmt.Fprintf(&token, "[%d]", number)
		}
		rendered := token.String()
		if rendered == previous && strings.TrimSpace(pending) == "" {
			lastEnd = cite.end
			continue
		}
		out.WriteString(pending)
		out.WriteString(rendered)
		previous = rendered
		lastEnd = cite.end
	}
	out.WriteString(text[lastEnd:])
	return out.String()
}

// MergeSources replaces citations to every number in mergeWith with keep, then
// normalizes the report. The first usable record provides the retained metadata.
func MergeSources(r *Report, keep int, mergeWith []int) error {
	if r == nil {
		return errors.New("报告不存在")
	}
	if keep <= 0 {
		return errors.New("必须指定保留的来源编号")
	}
	selected := map[int]bool{keep: true}
	for _, number := range mergeWith {
		if number > 0 {
			selected[number] = true
		}
	}
	if len(selected) < 2 {
		return errors.New("至少选择两条来源进行合并")
	}

	var records []Source
	keepFound := false
	for _, src := range r.Sources {
		if selected[src.Number] {
			records = append(records, src)
			if src.Number == keep {
				keepFound = true
			}
		}
	}
	if len(records) < 2 || !keepFound {
		return errors.New("所选来源不存在或数量不足")
	}

	chosen := records[0]
	for _, src := range records {
		if src.Number == keep {
			chosen = src
			break
		}
	}
	for _, src := range records {
		if src.Number != keep {
			fillMissingFields(&chosen, src)
		}
	}

	merged := make([]Source, 0, len(r.Sources))
	for _, src := range r.Sources {
		if !selected[src.Number] {
			merged = append(merged, src)
			continue
		}
		if src.Number == keep {
			merged = append(merged, chosen)
		}
	}
	r.Sources = merged

	for i := range r.Paragraphs {
		r.Paragraphs[i].Text = replaceCitationNumbers(r.Paragraphs[i].Text, selected, keep)
	}
	Normalize(r)
	return nil
}

func replaceCitationNumbers(text string, selected map[int]bool, keep int) string {
	return citationPattern.ReplaceAllStringFunc(text, func(token string) string {
		sub := citationPattern.FindStringSubmatch(token)
		if len(sub) != 2 {
			return token
		}
		parts := strings.FieldsFunc(sub[1], func(r rune) bool {
			return r == ',' || r == '，' || r == ' ' || r == '\t'
		})
		seen := make(map[int]bool)
		var result strings.Builder
		for _, part := range parts {
			number, err := strconv.Atoi(part)
			if err != nil || number <= 0 {
				continue
			}
			if selected[number] {
				number = keep
			}
			if seen[number] {
				continue
			}
			seen[number] = true
			fmt.Fprintf(&result, "[%d]", number)
		}
		if result.Len() == 0 {
			return token
		}
		return result.String()
	})
}

func SortedSources(sources []Source) []Source {
	result := append([]Source(nil), sources...)
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].Number < result[j].Number
	})
	return result
}
