package classifier

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"churnlens/internal/domain"
)

const (
	StrategyHybrid = "hybrid"
	StrategyRules  = "rules"
	StrategyModel  = "model"

	RuleV202610 = "rules-2026.10"
	RuleV202611 = "rules-2026.11"

	ModelV2 = "mock-v2"
	ModelV3 = "mock-v3"
)

var (
	RuleVersions  = []string{RuleV202610, RuleV202611}
	ModelVersions = []string{ModelV2, ModelV3}
	Strategies    = []string{StrategyHybrid, StrategyRules, StrategyModel}
)

type candidate struct {
	code     string
	score    int
	summary  string
	evidence []domain.Evidence
}

func DefaultConfig() domain.EngineConfig {
	return domain.EngineConfig{
		Strategy:     StrategyHybrid,
		RuleVersion:  RuleV202611,
		ModelVersion: ModelV3,
	}
}

func NormalizeConfig(cfg domain.EngineConfig) (domain.EngineConfig, error) {
	if cfg.Strategy == "" {
		cfg.Strategy = StrategyHybrid
	}
	if cfg.RuleVersion == "" {
		cfg.RuleVersion = RuleV202611
	}
	if cfg.ModelVersion == "" {
		cfg.ModelVersion = ModelV3
	}
	if !slices.Contains(Strategies, cfg.Strategy) {
		return cfg, fmt.Errorf("不支持的归因策略 %q", cfg.Strategy)
	}
	if !slices.Contains(RuleVersions, cfg.RuleVersion) {
		return cfg, fmt.Errorf("不支持的规则版本 %q", cfg.RuleVersion)
	}
	if !slices.Contains(ModelVersions, cfg.ModelVersion) {
		return cfg, fmt.Errorf("不支持的模型版本 %q", cfg.ModelVersion)
	}
	return cfg, nil
}

func Analyze(user domain.User, cfg domain.EngineConfig, now time.Time) (domain.Classification, error) {
	cfg, err := NormalizeConfig(cfg)
	if err != nil {
		return domain.Classification{}, err
	}

	var ruleScores, modelScores map[string]candidate
	if cfg.Strategy == StrategyRules || cfg.Strategy == StrategyHybrid {
		ruleScores = scoreByRules(user, cfg.RuleVersion)
	}
	if cfg.Strategy == StrategyModel || cfg.Strategy == StrategyHybrid {
		modelScores = scoreByMockModel(user, cfg.ModelVersion)
	}

	merged := mergeCandidates(ruleScores, modelScores, cfg.Strategy)
	threshold, maxReasons := selectionPolicy(cfg)
	reasons := buildReasons(merged, threshold, maxReasons, user.ChurnDate)

	classification := domain.Classification{
		UserID:       user.ID,
		CreatedAt:    now.UTC().Format(time.RFC3339),
		Strategy:     cfg.Strategy,
		RuleVersion:  cfg.RuleVersion,
		ModelVersion: cfg.ModelVersion,
		Reasons:      reasons,
	}
	if len(reasons) > 0 {
		classification.PrimaryReason = reasons[0].Code
	}
	return classification, nil
}

func mergeCandidates(ruleScores, modelScores map[string]candidate, strategy string) []candidate {
	merged := make(map[string]candidate)
	add := func(source candidate, fromModel bool) {
		current, ok := merged[source.code]
		if !ok {
			merged[source.code] = source
			return
		}
		if source.score > current.score {
			current.score = source.score
		}
		current.evidence = append(current.evidence, source.evidence...)
		if source.summary != "" {
			current.summary = source.summary
		}
		if fromModel && strategy == StrategyHybrid && source.score >= 35 {
			current.score += 4
		}
		merged[source.code] = current
	}

	for _, code := range reasonCodes() {
		if value, ok := ruleScores[code]; ok {
			add(value, false)
		}
		if value, ok := modelScores[code]; ok {
			add(value, true)
		}
	}

	result := make([]candidate, 0, len(merged))
	for _, value := range merged {
		value.score = min(value.score, 99)
		result = append(result, value)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].score != result[j].score {
			return result[i].score > result[j].score
		}
		return reasonIndex(result[i].code) < reasonIndex(result[j].code)
	})
	return result
}

func buildReasons(candidates []candidate, threshold, maxReasons int, observedAt string) []domain.Reason {
	if len(candidates) == 0 {
		return nil
	}
	selected := candidates[:1]
	for _, value := range candidates[1:] {
		if len(selected) >= maxReasons || value.score < threshold {
			break
		}
		selected = append(selected, value)
	}

	reasons := make([]domain.Reason, 0, len(selected))
	for index, value := range selected {
		evidence := append([]domain.Evidence(nil), value.evidence...)
		for evidenceIndex := range evidence {
			if evidence[evidenceIndex].ObservedAt == "" {
				evidence[evidenceIndex].ObservedAt = observedAt
			}
		}
		reasons = append(reasons, domain.Reason{
			Code:     value.code,
			Label:    domain.ReasonLabel(value.code),
			Score:    value.score,
			Rank:     index + 1,
			Summary:  value.summary,
			Evidence: evidence,
		})
	}
	return reasons
}

func selectionPolicy(cfg domain.EngineConfig) (int, int) {
	switch cfg.Strategy {
	case StrategyRules:
		if cfg.RuleVersion == RuleV202610 {
			return 58, 2
		}
		return 34, 3
	case StrategyModel:
		if cfg.ModelVersion == ModelV2 {
			return 52, 2
		}
		return 34, 3
	default:
		if cfg.RuleVersion == RuleV202610 || cfg.ModelVersion == ModelV2 {
			return 46, 2
		}
		return 32, 3
	}
}

func reasonCodes() []string {
	result := make([]string, 0, len(domain.ReasonCatalog))
	for _, reason := range domain.ReasonCatalog {
		result = append(result, reason.Code)
	}
	return result
}

func reasonIndex(code string) int {
	for index, reason := range domain.ReasonCatalog {
		if reason.Code == code {
			return index
		}
	}
	return len(domain.ReasonCatalog)
}

func capScore(score int) int {
	return min(max(score, 0), 99)
}
