package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"citationdesk/internal/domain"
	"citationdesk/internal/store"
	"citationdesk/internal/verify"
)

type Handler struct {
	store  *store.Store
	engine *verify.Engine
}

type commandResponse struct {
	Workspace domain.Computed `json:"workspace"`
	Message   string          `json:"message"`
	ClaimID   string          `json:"claim_id,omitempty"`
}

func New(store *store.Store, engine *verify.Engine) http.Handler {
	handler := &Handler{store: store, engine: engine}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workspace", handler.getWorkspace)
	mux.HandleFunc("POST /api/verify", handler.runVerification)
	mux.HandleFunc("POST /api/claims/{claimID}/repair", handler.repairCitation)
	mux.HandleFunc("POST /api/claims/{claimID}/dedupe", handler.dedupeCitations)
	mux.HandleFunc("POST /api/claims/{claimID}/citations/{citationID}/sync", handler.syncCitationVersion)
	mux.HandleFunc("POST /api/manual/{entryID}", handler.updateManualEntry)
	mux.HandleFunc("POST /api/sources/{sourceID}/refresh", handler.refreshSource)
	mux.HandleFunc("POST /api/reset", handler.reset)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	return mux
}

func (h *Handler) getWorkspace(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.engine.Compute(h.store.View()))
}

func (h *Handler) runVerification(w http.ResponseWriter, _ *http.Request) {
	state, err := h.store.Mutate(func(workspace *domain.Workspace) error {
		now := time.Now().UTC()
		workspace.Report.UpdatedAt = now
		addActivity(workspace, "verified", "已重新运行本地证据对齐，引用编号与回链同步完成。", now)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, commandResponse{
		Workspace: h.engine.Compute(state),
		Message:   "核查完成，引用编号与正文回链已同步。",
	})
}

type repairRequest struct {
	CitationID string `json:"citation_id"`
	SourceID   string `json:"source_id"`
	Quote      string `json:"quote"`
}

func (h *Handler) repairCitation(w http.ResponseWriter, r *http.Request) {
	var request repairRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	claimID := r.PathValue("claimID")
	message := "引用已修复，编号、正文回链和来源清单已同步更新。"
	state, err := h.store.Mutate(func(workspace *domain.Workspace) error {
		claim := findClaim(workspace, claimID)
		if claim == nil {
			return errors.New("claim not found")
		}
		citation := findCitation(claim, request.CitationID)
		if citation == nil {
			return errors.New("citation not found")
		}
		source := findSource(workspace, request.SourceID)
		if source == nil {
			return errors.New("replacement source not found")
		}
		citation.SourceID = source.ID
		citation.SourceVersion = source.Version
		citation.Quote = strings.TrimSpace(request.Quote)
		now := time.Now().UTC()
		claim.Note = ""
		workspace.Report.UpdatedAt = now
		addActivity(workspace, "citation_repaired",
			fmt.Sprintf("第 %02d 条主张的失效引用已关联到 %s。", claim.Order, source.Publisher), now)
		return nil
	})
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, commandResponse{
		Workspace: h.engine.Compute(state),
		Message:   message,
		ClaimID:   claimID,
	})
}

func (h *Handler) dedupeCitations(w http.ResponseWriter, r *http.Request) {
	claimID := r.PathValue("claimID")
	removed := 0
	state, err := h.store.Mutate(func(workspace *domain.Workspace) error {
		claim := findClaim(workspace, claimID)
		if claim == nil {
			return errors.New("claim not found")
		}
		groupKeys := make(map[string]bool)
		kept := make([]domain.Citation, 0, len(claim.Citations))
		for _, citation := range claim.Citations {
			source := findSource(workspace, citation.SourceID)
			if source == nil {
				kept = append(kept, citation)
				continue
			}
			key := sourceKey(*source)
			if groupKeys[key] {
				claim.Text = strings.ReplaceAll(claim.Text, "{{"+citation.ID+"}}", "")
				removed++
				continue
			}
			groupKeys[key] = true
			kept = append(kept, citation)
		}
		claim.Citations = kept
		if removed > 0 {
			now := time.Now().UTC()
			workspace.Report.UpdatedAt = now
			addActivity(workspace, "duplicate_merged",
				fmt.Sprintf("第 %02d 条主张合并了 %d 个重复引用。", claim.Order, removed), now)
		}
		return nil
	})
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	message := "未发现可合并的重复引用。"
	if removed > 0 {
		message = fmt.Sprintf("已合并 %d 个重复引用，来源编号与正文回链已重新计算。", removed)
	}
	writeJSON(w, http.StatusOK, commandResponse{
		Workspace: h.engine.Compute(state),
		Message:   message,
		ClaimID:   claimID,
	})
}

func (h *Handler) syncCitationVersion(w http.ResponseWriter, r *http.Request) {
	claimID := r.PathValue("claimID")
	citationID := r.PathValue("citationID")
	state, err := h.store.Mutate(func(workspace *domain.Workspace) error {
		claim := findClaim(workspace, claimID)
		if claim == nil {
			return errors.New("claim not found")
		}
		citation := findCitation(claim, citationID)
		if citation == nil {
			return errors.New("citation not found")
		}
		source := findSource(workspace, citation.SourceID)
		if source == nil {
			return errors.New("source not found")
		}
		oldVersion := citation.SourceVersion
		citation.SourceVersion = source.Version
		now := time.Now().UTC()
		workspace.Report.UpdatedAt = now
		addActivity(workspace, "version_synced",
			fmt.Sprintf("第 %02d 条主张的来源版本由 %s 同步至 %s。", claim.Order, oldVersion, source.Version), now)
		return nil
	})
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, commandResponse{
		Workspace: h.engine.Compute(state),
		Message:   "已同步至来源当前版本，正文回链保持不变。",
		ClaimID:   claimID,
	})
}

type manualRequest struct {
	Note     string `json:"note"`
	Resolved bool   `json:"resolved"`
}

func (h *Handler) updateManualEntry(w http.ResponseWriter, r *http.Request) {
	var request manualRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	entryID := r.PathValue("entryID")
	state, err := h.store.Mutate(func(workspace *domain.Workspace) error {
		for index := range workspace.ManualEntries {
			entry := &workspace.ManualEntries[index]
			if entry.ID != entryID {
				continue
			}
			entry.Note = strings.TrimSpace(request.Note)
			entry.Resolved = request.Resolved
			now := time.Now().UTC()
			entry.LastReviewed = now
			workspace.Report.UpdatedAt = now
			action := "保留人工处理"
			if entry.Resolved {
				action = "完成人工处理"
			}
			addActivity(workspace, "manual_updated", entry.SectionName+"附注已"+action+"。", now)
			return nil
		}
		return errors.New("manual entry not found")
	})
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, commandResponse{
		Workspace: h.engine.Compute(state),
		Message:   "人工处理记录已保存，原始引用文本保持不变。",
	})
}

type refreshRequest struct {
	Version       string   `json:"version"`
	Content       []string `json:"content"`
	UpdateSummary string   `json:"update_summary"`
}

func (h *Handler) refreshSource(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	if err := decodeOptionalJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	sourceID := r.PathValue("sourceID")
	state, err := h.store.Mutate(func(workspace *domain.Workspace) error {
		source := findSource(workspace, sourceID)
		if source == nil {
			return errors.New("source not found")
		}
		now := time.Now().UTC()
		source.RetrievedAt = now
		source.UpdatedAt = now
		if request.Version != "" && request.Version != source.Version {
			source.PreviousVersion = source.Version
			source.Version = request.Version
		}
		if len(request.Content) > 0 {
			source.Content = request.Content
		}
		if request.UpdateSummary != "" {
			source.UpdateSummary = request.UpdateSummary
		}
		workspace.Report.UpdatedAt = now
		addActivity(workspace, "source_refreshed",
			fmt.Sprintf("%s 已刷新至 %s 版。", source.Publisher, source.Version), now)
		return nil
	})
	if err != nil {
		writeError(w, statusForError(err), err)
		return
	}
	writeJSON(w, http.StatusOK, commandResponse{
		Workspace: h.engine.Compute(state),
		Message:   "来源已刷新，受影响的引用已标记为版本更新。",
	})
}

func (h *Handler) reset(w http.ResponseWriter, _ *http.Request) {
	state, err := h.store.Reset()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, commandResponse{
		Workspace: h.engine.Compute(state),
		Message:   "演示数据已恢复。",
	})
}

func findClaim(workspace *domain.Workspace, id string) *domain.Claim {
	for index := range workspace.Claims {
		if workspace.Claims[index].ID == id {
			return &workspace.Claims[index]
		}
	}
	return nil
}

func findCitation(claim *domain.Claim, id string) *domain.Citation {
	for index := range claim.Citations {
		if claim.Citations[index].ID == id {
			return &claim.Citations[index]
		}
	}
	return nil
}

func findSource(workspace *domain.Workspace, id string) *domain.Source {
	for index := range workspace.Sources {
		if workspace.Sources[index].ID == id {
			return &workspace.Sources[index]
		}
	}
	return nil
}

func sourceKey(source domain.Source) string {
	if key := strings.ToLower(strings.TrimSpace(source.GroupKey)); key != "" {
		return key
	}
	parsed, err := url.Parse(strings.TrimSpace(source.URL))
	if err == nil && parsed.Host != "" {
		return strings.TrimPrefix(strings.ToLower(parsed.Host), "www.") +
			strings.TrimRight(parsed.EscapedPath(), "/")
	}
	return strings.ToLower(strings.TrimSpace(source.Title))
}

func addActivity(workspace *domain.Workspace, kind, message string, at time.Time) {
	workspace.Activity = append([]domain.Activity{{
		ID:      fmt.Sprintf("act-%d", at.UnixNano()),
		Kind:    kind,
		Message: message,
		At:      at,
	}}, workspace.Activity...)
	if len(workspace.Activity) > 30 {
		workspace.Activity = workspace.Activity[:30]
	}
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

func decodeOptionalJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("invalid request body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func statusForError(err error) int {
	if strings.Contains(err.Error(), "not found") {
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}
