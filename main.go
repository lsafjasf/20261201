package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	flag.Parse()
	store, err := OpenStore("data/db.json")
	if err != nil {
		log.Fatal(err)
	}
	s := &server{store: store}

	mux := http.NewServeMux()
	// 标签体系（管理员）
	mux.HandleFunc("GET /api/tags", s.listTags)
	mux.HandleFunc("POST /api/tags", s.createTag)
	mux.HandleFunc("PUT /api/tags/{id}", s.updateTag)
	mux.HandleFunc("DELETE /api/tags/{id}", s.deleteTag)
	// 文章与打标
	mux.HandleFunc("GET /api/articles", s.listArticles)
	mux.HandleFunc("POST /api/articles/import", s.importArticles)
	mux.HandleFunc("POST /api/articles/{id}/tags", s.addManualTag)
	mux.HandleFunc("POST /api/articles/{id}/confirm", s.confirmTag)
	mux.HandleFunc("DELETE /api/articles/{id}/tags/{tagId}", s.removeTag)
	// 重跑与历史
	mux.HandleFunc("POST /api/rerun", s.rerun)
	mux.HandleFunc("GET /api/runs", s.listRuns)
	// 迁移
	mux.HandleFunc("GET /api/migrations", s.listMigrations)
	mux.HandleFunc("POST /api/migrations/preview", s.previewMigration)
	mux.HandleFunc("POST /api/migrations/{id}/apply", s.applyMigration)
	// 前端
	mux.Handle("/", http.FileServer(http.Dir("static")))

	log.Println("listening on http://localhost" + *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
