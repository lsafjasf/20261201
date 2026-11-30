package main

import (
	"flag"
	"log"
	"net/http"

	"resumereview/internal/seed"
	"resumereview/internal/server"
	"resumereview/internal/service"
	"resumereview/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 文件存储目录")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	svc := service.New(st)

	if list, err := st.List(); err == nil && len(list) == 0 {
		c, err := svc.Create(seed.V1, "seed-v1.txt")
		if err != nil {
			log.Fatalf("写入种子首版失败: %v", err)
		}
		if _, err := svc.UploadVersion(c.ID, seed.V2, "seed-v2.txt"); err != nil {
			log.Fatalf("写入种子新版失败: %v", err)
		}
		log.Printf("已写入示例候选人 %s（含两版简历）", c.ID)
	}

	srv, err := server.New(svc, st)
	if err != nil {
		log.Fatalf("初始化 HTTP 服务失败: %v", err)
	}
	log.Printf("简历审核服务监听 %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
