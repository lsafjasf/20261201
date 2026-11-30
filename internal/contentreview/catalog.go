package contentreview

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type CatalogError struct {
	Message string
}

func (e *CatalogError) Error() string {
	return e.Message
}

func LoadCatalog(path string) (*Catalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取规则文件: %w", err)
	}
	var catalog Catalog
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, fmt.Errorf("解析规则文件: %w", err)
	}
	if err := validateCatalog(&catalog); err != nil {
		return nil, err
	}
	return &catalog, nil
}

func validateCatalog(catalog *Catalog) error {
	if strings.TrimSpace(catalog.Model.Provider) == "" {
		return errors.New("规则目录缺少模型提供商")
	}
	if len(catalog.Versions) == 0 {
		return errors.New("规则目录没有规则版本")
	}
	activeByType := map[string]string{}
	seenVersion := map[string]bool{}
	for index := range catalog.Versions {
		version := &catalog.Versions[index]
		if version.ID == "" || version.ArticleType == "" || version.Version <= 0 {
			return fmt.Errorf("规则版本缺少 id、articleType 或 version")
		}
		if seenVersion[version.ID] {
			return fmt.Errorf("规则版本 id 重复: %s", version.ID)
		}
		seenVersion[version.ID] = true
		if _, err := time.Parse("2006-01-02", version.EffectiveDate); err != nil {
			return fmt.Errorf("规则版本 %s 的 effectiveDate 无效", version.ID)
		}
		if version.Active {
			if previous := activeByType[version.ArticleType]; previous != "" {
				return fmt.Errorf("文章类型 %s 同时存在生效版本 %s 与 %s", version.ArticleType, previous, version.ID)
			}
			activeByType[version.ArticleType] = version.ID
		}
		seenRule := map[string]bool{}
		for _, rule := range version.Rules {
			if rule.ID == "" || rule.Name == "" || rule.Scope == "" {
				return fmt.Errorf("规则版本 %s 存在不完整规则", version.ID)
			}
			if seenRule[rule.ID] {
				return fmt.Errorf("规则版本 %s 内规则 id 重复: %s", version.ID, rule.ID)
			}
			seenRule[rule.ID] = true
			if rule.Severity != SeverityBlocking && rule.Severity != SeverityAdvisory {
				return fmt.Errorf("规则 %s 的 severity 无效", rule.ID)
			}
			if rule.Channel != ChannelContent && rule.Channel != ChannelAttachments {
				return fmt.Errorf("规则 %s 的 channel 无效", rule.ID)
			}
			if rule.Priority < 0 || rule.Priority > 100 {
				return fmt.Errorf("规则 %s 的 priority 必须在 0-100 之间", rule.ID)
			}
		}
	}
	for articleType, label := range articleTypeLabels(catalog.Versions) {
		if activeByType[articleType] == "" {
			return fmt.Errorf("文章类型 %s (%s) 没有生效规则版本", articleType, label)
		}
	}
	return nil
}

func articleTypeLabels(versions []RuleVersion) map[string]string {
	labels := map[string]string{}
	for _, version := range versions {
		labels[version.ArticleType] = version.TypeLabel
	}
	return labels
}

func (c *Catalog) ActiveVersion(articleType string) (*RuleVersion, error) {
	for index := range c.Versions {
		version := &c.Versions[index]
		if version.ArticleType == articleType && version.Active {
			return version, nil
		}
	}
	return nil, &CatalogError{Message: fmt.Sprintf("文章类型 %q 没有生效规则版本", articleType)}
}

func (c *Catalog) ArticleTypes() []ArticleTypeInfo {
	active := map[string]*RuleVersion{}
	order := make([]string, 0)
	for index := range c.Versions {
		version := &c.Versions[index]
		if _, ok := active[version.ArticleType]; !ok {
			order = append(order, version.ArticleType)
		}
		if version.Active {
			active[version.ArticleType] = version
		}
	}
	types := make([]ArticleTypeInfo, 0, len(order))
	for _, articleType := range order {
		version := active[articleType]
		if version == nil {
			continue
		}
		types = append(types, ArticleTypeInfo{
			Type:          articleType,
			Label:         version.TypeLabel,
			RuleVersionID: version.ID,
			Version:       version.Version,
			EffectiveDate: version.EffectiveDate,
			RuleCount:     len(version.Rules),
		})
	}
	return types
}

type ArticleTypeInfo struct {
	Type          string `json:"type"`
	Label         string `json:"label"`
	RuleVersionID string `json:"ruleVersionId"`
	Version       int    `json:"version"`
	EffectiveDate string `json:"effectiveDate"`
	RuleCount     int    `json:"ruleCount"`
}
