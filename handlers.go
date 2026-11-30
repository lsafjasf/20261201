package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

type server struct{ store *Store }

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	if errors.Is(err, errNotFound) {
		code = http.StatusNotFound
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, err)
		return err
	}
	return nil
}

// ---- 标签体系（管理员维护） ----

func (s *server) listTags(w http.ResponseWriter, r *http.Request) {
	s.store.View(func(db *DB) { writeJSON(w, 200, db.Tags) })
}

func (s *server) createTag(w http.ResponseWriter, r *http.Request) {
	var t Tag
	if decode(w, r, &t) != nil {
		return
	}
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		writeErr(w, errors.New("标签名不能为空"))
		return
	}
	switch t.Dimension {
	case DimTheme, DimObject, DimSource:
	default:
		writeErr(w, errors.New("维度必须是 theme/object/source"))
		return
	}
	err := s.store.Update(func(db *DB) error {
		if resolveTagID(db, t.Name) != "" {
			return errors.New("标签或同义词已存在: " + t.Name)
		}
		t.ID = newID("tag", len(db.Tags))
		t.CreatedAt = now()
		db.Tags = append(db.Tags, t)
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, t)
}

func (s *server) updateTag(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var patch Tag
	if decode(w, r, &patch) != nil {
		return
	}
	err := s.store.Update(func(db *DB) error {
		t := findTag(db, id)
		if t == nil {
			return errNotFound
		}
		if patch.Name != "" {
			t.Name = patch.Name
		}
		if patch.Dimension != "" {
			t.Dimension = patch.Dimension
		}
		t.Synonyms = patch.Synonyms
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *server) deleteTag(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Update(func(db *DB) error {
		for i := range db.Tags {
			if db.Tags[i].ID == id {
				db.Tags = append(db.Tags[:i], db.Tags[i+1:]...)
				return nil
			}
		}
		return errNotFound
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// ---- 文章：导入 / 查询 / 人工标签 ----

func (s *server) listArticles(w http.ResponseWriter, r *http.Request) {
	s.store.View(func(db *DB) {
		writeJSON(w, 200, map[string]any{"articles": db.Articles, "tags": db.Tags})
	})
}

// importArticles 批量导入，Body: [{title, content, source}]
func (s *server) importArticles(w http.ResponseWriter, r *http.Request) {
	var items []Article
	if decode(w, r, &items) != nil {
		return
	}
	if len(items) == 0 {
		writeErr(w, errors.New("导入内容为空"))
		return
	}
	var run Run
	err := s.store.Update(func(db *DB) error {
		run = ImportArticles(db, items)
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, run)
}

// addManualTag 人工打标：同义归并后加入，origin=manual，永不被自动流程覆盖。
func (s *server) addManualTag(w http.ResponseWriter, r *http.Request) {
	artID := r.PathValue("id")
	var body struct {
		Tag string `json:"tag"` // 标签名或同义词
	}
	if decode(w, r, &body) != nil {
		return
	}
	err := s.store.Update(func(db *DB) error {
		a := findArticle(db, artID)
		if a == nil {
			return errNotFound
		}
		id := resolveTagID(db, body.Tag)
		if id == "" {
			return errors.New("未识别的标签: " + body.Tag)
		}
		for _, t := range a.Tags {
			if t.TagID == id {
				return errors.New("标签已存在")
			}
		}
		a.Tags = append(a.Tags, ArticleTag{TagID: id, Origin: "manual", Confirmed: true})
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// confirmTag 确认/取消确认某文章上的标签。
func (s *server) confirmTag(w http.ResponseWriter, r *http.Request) {
	artID := r.PathValue("id")
	var body struct {
		TagID     string `json:"tagId"`
		Confirmed bool   `json:"confirmed"`
	}
	if decode(w, r, &body) != nil {
		return
	}
	err := s.store.Update(func(db *DB) error {
		a := findArticle(db, artID)
		if a == nil {
			return errNotFound
		}
		for i := range a.Tags {
			if a.Tags[i].TagID == body.TagID {
				a.Tags[i].Confirmed = body.Confirmed
				return nil
			}
		}
		return errNotFound
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// removeTag 删除文章上的某个标签（人工操作）。
func (s *server) removeTag(w http.ResponseWriter, r *http.Request) {
	artID := r.PathValue("id")
	tagID := r.PathValue("tagId")
	err := s.store.Update(func(db *DB) error {
		a := findArticle(db, artID)
		if a == nil {
			return errNotFound
		}
		for i := range a.Tags {
			if a.Tags[i].TagID == tagID {
				a.Tags = append(a.Tags[:i], a.Tags[i+1:]...)
				return nil
			}
		}
		return errNotFound
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// ---- 重跑与运行历史 ----

func (s *server) rerun(w http.ResponseWriter, r *http.Request) {
	var run Run
	err := s.store.Update(func(db *DB) error {
		run = Rerun(db)
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, run)
}

func (s *server) listRuns(w http.ResponseWriter, r *http.Request) {
	s.store.View(func(db *DB) { writeJSON(w, 200, db.Runs) })
}

// ---- 旧标签迁移 ----

// previewMigration Body: {"mapping": {"oldTagId": "newTagId"}}
// 生成迁移记录并列出受影响文章。
func (s *server) previewMigration(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mapping map[string]string `json:"mapping"`
	}
	if decode(w, r, &body) != nil {
		return
	}
	if len(body.Mapping) == 0 {
		writeErr(w, errors.New("映射不能为空"))
		return
	}
	var m Migration
	err := s.store.Update(func(db *DB) error {
		var e error
		m, e = PreviewMigration(db, body.Mapping)
		return e
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, m)
}

func (s *server) applyMigration(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Update(func(db *DB) error { return ApplyMigration(db, id) })
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "applied"})
}

func (s *server) listMigrations(w http.ResponseWriter, r *http.Request) {
	s.store.View(func(db *DB) { writeJSON(w, 200, db.Migrations) })
}
