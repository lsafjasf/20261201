package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	data := flag.String("data", "data/project.json", "数据文件路径")
	flag.Parse()
	store, err := OpenStore(*data)
	if err != nil {
		log.Fatalf("打开存储失败: %v", err)
	}
	srv := NewServer(store)
	log.Printf("项目资料摘要系统已启动: http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.routes()))
}
