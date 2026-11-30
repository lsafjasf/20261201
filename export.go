package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET")
		return
	}
	format := strings.ToLower(fallback(r.URL.Query().Get("format"), "csv"))
	periodKey := fallback(r.URL.Query().Get("period"), "week")
	roleKey := fallback(r.URL.Query().Get("role"), "all")
	snapshotID := strings.TrimSpace(r.URL.Query().Get("snapshot"))
	now := s.now()

	var snapshot *Snapshot
	var report *Report
	if snapshotID != "" {
		item, err := s.store.Snapshot(snapshotID)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		snapshot = &item
		periodKey, roleKey = item.Period, item.Role
	} else {
		item, err := s.store.Report(periodKey, roleKey, now)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		report = &item
	}

	period := periodByKey(periodKey)
	role := roleByKey(roleKey)
	extension := format
	if format != "csv" && format != "json" {
		writeError(w, http.StatusBadRequest, "format 仅支持 csv 或 json")
		return
	}
	filenameBase := fmt.Sprintf("knowledge-gap-%s-%s-%s", now.Format("20060102"), period.Key, role.Key)
	if snapshot != nil {
		filenameBase = "knowledge-gap-snapshot-" + snapshot.ID
	}
	setDownloadHeaders(w, filenameBase+"."+extension, "知识缺口报告_"+now.Format("2006-01-02")+"_"+period.Label+"_"+role.Label+"."+extension)

	if format == "json" {
		payload := map[string]any{
			"kind": "knowledge-gap-report", "exported_at": now,
			"period": period, "role": role, "exported_by": role.Label,
		}
		if snapshot != nil {
			payload["snapshot"] = snapshot
		} else {
			payload["report"] = report
		}
		encoder := json.NewEncoder(w)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(payload)
		return
	}

	var content bytes.Buffer
	content.WriteString("\ufeff")
	writer := csv.NewWriter(&content)
	_ = writer.Write([]string{"知识缺口报告"})
	_ = writer.Write([]string{"周期", period.Label, "角色", role.Label, "统计范围", scopeLabel(role)})
	if snapshot != nil {
		_ = writer.Write([]string{"快照", snapshot.ID, "截止", snapshot.End.Format(time.RFC3339)})
	} else {
		_ = writer.Write([]string{"统计区间", report.Start.Format(time.RFC3339), "至", report.End.Format(time.RFC3339)})
	}
	_ = writer.Write([]string{"去重口径", "跨租户、部门、会话与时间只计一个主题"})
	_ = writer.Write([]string{})

	totals := Totals{}
	if snapshot != nil {
		totals = Totals{
			UniqueCount: snapshot.UniqueCount, ActiveCount: snapshot.ActiveCount,
			IgnoredCount: snapshot.IgnoredCount, EvidenceCount: snapshot.EvidenceCount,
			TenantCount: snapshot.TenantCount, DepartmentCount: snapshot.DepartmentCount,
			ReopenedCount: snapshot.ReopenedCount,
		}
	} else {
		totals = report.Totals
	}
	_ = writer.Write([]string{"指标", "数量"})
	_ = writer.Write([]string{"唯一主题", fmt.Sprintf("%d", totals.UniqueCount)})
	_ = writer.Write([]string{"待处理主题", fmt.Sprintf("%d", totals.ActiveCount)})
	_ = writer.Write([]string{"已忽略主题", fmt.Sprintf("%d", totals.IgnoredCount)})
	_ = writer.Write([]string{"证据条数", fmt.Sprintf("%d", totals.EvidenceCount)})
	_ = writer.Write([]string{"覆盖租户", fmt.Sprintf("%d", totals.TenantCount)})
	_ = writer.Write([]string{"覆盖部门", fmt.Sprintf("%d", totals.DepartmentCount)})
	_ = writer.Write([]string{"本期重开", fmt.Sprintf("%d", totals.ReopenedCount)})
	_ = writer.Write([]string{})
	_ = writer.Write([]string{"主题ID", "代表问法", "意图", "状态", "证据数", "租户数", "部门数", "首次出现", "最近出现", "来源"})
	if snapshot != nil {
		for _, item := range snapshot.Items {
			_ = writer.Write([]string{
				item.TopicID, item.RepresentativeQuestion, "", statusLabel(item.Status),
				fmt.Sprintf("%d", item.EvidenceCount), fmt.Sprintf("%d", item.TenantCount),
				fmt.Sprintf("%d", item.DepartmentCount), item.FirstSeen.Format("2006-01-02 15:04"),
				item.LastSeen.Format("2006-01-02 15:04"), "历史快照",
			})
		}
	} else {
		for _, topic := range report.Topics {
			_ = writer.Write([]string{
				topic.ID, topic.RepresentativeQuestion, topic.CanonicalIntent, statusLabel(topic.Status),
				fmt.Sprintf("%d", topic.EvidenceCount), fmt.Sprintf("%d", topic.TenantCount),
				fmt.Sprintf("%d", topic.DepartmentCount), topic.FirstSeen.Format("2006-01-02 15:04"),
				topic.LastSeen.Format("2006-01-02 15:04"), formatSources(topic.Sources),
			})
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		writeError(w, http.StatusInternalServerError, "生成 CSV 失败")
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content.Bytes())
}

func formatSources(sources []SourceSummary) string {
	parts := make([]string, 0, len(sources))
	for _, source := range sources {
		parts = append(parts, fmt.Sprintf("%s/%s/%s×%d", source.Tenant, source.Department, source.Channel, source.Count))
	}
	return strings.Join(parts, "；")
}

func statusLabel(status string) string {
	if status == statusIgnored {
		return "已忽略"
	}
	return "待处理"
}

func setDownloadHeaders(w http.ResponseWriter, asciiName, utf8Name string) {
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(
		"attachment; filename=%q; filename*=UTF-8''%s",
		asciiName, url.PathEscape(utf8Name),
	))
}
