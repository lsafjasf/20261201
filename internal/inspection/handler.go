package inspection

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
)

// maxBodySize 限制单次请求体大小（照片为 base64 内嵌，留 12 MiB）。
const maxBodySize = 12 << 20

// Server 聚合路由所需的依赖。
type Server struct {
	Store       *Store
	Checkpoints []Checkpoint
	Mux         *http.ServeMux
}

// NewServer 构造应用路由。
func NewServer(store *Store, checkpoints []Checkpoint, webDir string) *Server {
	srv := &Server{Store: store, Checkpoints: checkpoints}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/checkpoints", srv.handleCheckpoints)
	mux.HandleFunc("GET /api/records", srv.handleListRecords)
	mux.HandleFunc("POST /api/records", srv.handleSubmit)
	mux.HandleFunc("POST /api/analyze", srv.handleAnalyze)
	mux.Handle("GET /", http.FileServer(http.Dir(webDir)))

	srv.Mux = mux
	return srv
}

func (s *Server) handleCheckpoints(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Checkpoints)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// decodeJSON 限制请求体大小并解析 JSON。
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "请求体超过 12 MiB 限制")
		} else {
			writeError(w, http.StatusBadRequest, "JSON 解析失败: "+err.Error())
		}
		return false
	}
	return true
}

func validateCheckpoint(s *Server, id string) bool {
	for _, cp := range s.Checkpoints {
		if cp.ID == id {
			return true
		}
	}
	return false
}

func validateOption(s *Server, checkpointID, option string) bool {
	for _, cp := range s.Checkpoints {
		if cp.ID != checkpointID {
			continue
		}
		for _, opt := range cp.Options {
			if opt == option {
				return true
			}
		}
	}
	return false
}

func blank(s string) bool {
	return strings.TrimSpace(s) == ""
}
