package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"socialcopy/internal/domain"
)

var ChannelOrder = []string{"xiaohongshu", "weibo", "wechat"}

type Book struct {
	raw    domain.RuleBook
	active domain.RuleVersion
	byName map[string]domain.RuleVersion
}

func Load(path string) (*Book, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read rules: %w", err)
	}
	var raw domain.RuleBook
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("decode rules: %w", err)
	}
	if len(raw.Versions) == 0 {
		return nil, fmt.Errorf("rules contain no versions")
	}

	byName := make(map[string]domain.RuleVersion, len(raw.Versions))
	for _, version := range raw.Versions {
		if version.Version == "" {
			return nil, fmt.Errorf("rule version name is empty")
		}
		if _, exists := byName[version.Version]; exists {
			return nil, fmt.Errorf("duplicate rule version %q", version.Version)
		}
		for _, channel := range ChannelOrder {
			rule, ok := version.Channels[channel]
			if !ok {
				return nil, fmt.Errorf("rule %s misses channel %s", version.Version, channel)
			}
			if rule.MaxLength <= 0 || rule.MaxLinks < 0 {
				return nil, fmt.Errorf("rule %s has invalid limits for %s", version.Version, channel)
			}
			if rule.LinkPolicy != domain.LinkAllowed &&
				rule.LinkPolicy != domain.LinkRequired &&
				rule.LinkPolicy != domain.LinkForbidden {
				return nil, fmt.Errorf("rule %s has invalid link policy for %s", version.Version, channel)
			}
		}
		byName[version.Version] = version
	}

	active, ok := byName[raw.ActiveVersion]
	if !ok {
		return nil, fmt.Errorf("active rule version %q does not exist", raw.ActiveVersion)
	}
	return &Book{raw: raw, active: active, byName: byName}, nil
}

func (b *Book) Active() domain.RuleVersion {
	return b.active
}

func (b *Book) Get(version string) (domain.RuleVersion, bool) {
	value, ok := b.byName[version]
	return value, ok
}

func (b *Book) Summaries() []domain.RuleSummary {
	result := make([]domain.RuleSummary, 0, len(b.raw.Versions))
	for _, version := range b.raw.Versions {
		result = append(result, domain.RuleSummary{
			Version:     version.Version,
			EffectiveAt: version.EffectiveAt,
			Note:        version.Note,
			Changes:     append([]string(nil), version.Changes...),
			Active:      version.Version == b.raw.ActiveVersion,
		})
	}
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].EffectiveAt.After(result[j].EffectiveAt)
	})
	return result
}
