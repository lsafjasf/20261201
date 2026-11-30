package main

import (
	"flag"
	"log"
	"net/http"

	"inspectionapp/internal/inspection"
)

func defaultCheckpoints() []inspection.Checkpoint {
	return []inspection.Checkpoint{
		{
			ID:      "cp-fire-extinguisher",
			Name:    "灭火器检查",
			Options: []string{"正常", "压力不足", "已过期", "缺失"},
		},
		{
			ID:      "cp-emergency-exit",
			Name:    "安全出口",
			Options: []string{"畅通", "堆物占用", "标识损坏", "门锁闭"},
		},
		{
			ID:      "cp-electrical-box",
			Name:    "配电箱",
			Options: []string{"正常", "箱门敞开", "线路裸露", "温度异常"},
		},
		{
			ID:      "cp-storage-area",
			Name:    "仓储区域",
			Options: []string{"合规", "超高堆放", "通道堵塞", "混放危化品"},
		},
	}
}

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/state.json", "JSON 状态文件路径")
	webDir := flag.String("web", "web", "前端静态文件目录")
	flag.Parse()

	store, err := inspection.NewStore(*dataPath)
	if err != nil {
		log.Fatalf("打开状态文件失败: %v", err)
	}

	server := inspection.NewServer(store, defaultCheckpoints(), *webDir)
	log.Printf("巡检服务监听 %s，状态文件 %s", *addr, *dataPath)
	if err := http.ListenAndServe(*addr, server.Mux); err != nil {
		log.Fatal(err)
	}
}
