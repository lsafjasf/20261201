package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"learningpath/internal/domain"
	"learningpath/internal/service"
	"learningpath/internal/store"
)

//go:embed static/*
var staticFS embed.FS

type API struct {
	svc *service.Service
	st  *store.Store
}

func New(svc *service.Service, st *store.Store) *API {
	return &API{svc: svc, st: st}
}

func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/materials", a.listMaterials)
	mux.HandleFunc("GET /api/courses", a.listCourses)
	mux.HandleFunc("GET /api/learners", a.listLearners)
	mux.HandleFunc("GET /api/courses/{courseID}/versions/{version}/path", a.getPath)
	mux.HandleFunc("POST /api/courses/{courseID}/versions/{version}/reorder", a.reorder)
	mux.HandleFunc("POST /api/courses/{courseID}/versions/{version}/replace", a.replaceNode)
	mux.HandleFunc("POST /api/materials/{id}/delist", a.delist)
	mux.HandleFunc("POST /api/learners/{learnerID}/complete", a.complete)
	mux.HandleFunc("POST /api/learners/{learnerID}/switch-version", a.switchVersion)

	web, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	return mux
}

func (a *API) listMaterials(w http.ResponseWriter, r *http.Request) {
	a.st.Read(func(db *domain.DB) {
		items := make([]domain.Material, 0, len(db.Materials))
		for _, mat := range db.Materials {
			items = append(items, mat)
		}
		writeJSON(w, http.StatusOK, items)
	})
}

func (a *API) listCourses(w http.ResponseWriter, r *http.Request) {
	a.st.Read(func(db *domain.DB) {
		items := make([]domain.Course, 0, len(db.Courses))
		for _, course := range db.Courses {
			items = append(items, course)
		}
		writeJSON(w, http.StatusOK, items)
	})
}

func (a *API) listLearners(w http.ResponseWriter, r *http.Request) {
	a.st.Read(func(db *domain.DB) {
		items := make([]domain.Learner, 0, len(db.Learners))
		for _, learner := range db.Learners {
			items = append(items, learner)
		}
		writeJSON(w, http.StatusOK, items)
	})
}

func (a *API) getPath(w http.ResponseWriter, r *http.Request) {
	learnerID := r.URL.Query().Get("learnerId")
	view, err := a.svc.GetPath(r.PathValue("courseID"), r.PathValue("version"), learnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (a *API) reorder(w http.ResponseWriter, r *http.Request) {
	view, err := a.svc.Reorder(r.PathValue("courseID"), r.PathValue("version"))
	if err != nil {
		if errors.Is(err, service.ErrConflict) {
			writeJSON(w, http.StatusConflict, view)
			return
		}
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type replaceReq struct {
	OldID string `json:"oldId"`
	NewID string `json:"newId"`
}

func (a *API) replaceNode(w http.ResponseWriter, r *http.Request) {
	var req replaceReq
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := a.svc.ReplaceNode(r.PathValue("courseID"), r.PathValue("version"), req.OldID, req.NewID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type delistReq struct {
	ReplacementID string `json:"replacementId"`
}

func (a *API) delist(w http.ResponseWriter, r *http.Request) {
	var req delistReq
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := a.svc.Delist(r.PathValue("id"), req.ReplacementID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type completeReq struct {
	CourseID   string `json:"courseId"`
	MaterialID string `json:"materialId"`
}

func (a *API) complete(w http.ResponseWriter, r *http.Request) {
	var req completeReq
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := a.svc.Complete(r.PathValue("learnerID"), req.CourseID, req.MaterialID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type switchReq struct {
	CourseID      string `json:"courseId"`
	TargetVersion string `json:"targetVersion"`
}

func (a *API) switchVersion(w http.ResponseWriter, r *http.Request) {
	var req switchReq
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	enr, err := a.svc.SwitchVersion(r.PathValue("learnerID"), req.CourseID, req.TargetVersion)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, enr)
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, store.ErrNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
