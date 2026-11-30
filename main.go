// Command leadscore 启动销售线索评分服务：JSON 文件持久化 + 内嵌静态页面。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"leadscore/internal/httpapi"
	"leadscore/internal/seed"
	"leadscore/internal/service"
	"leadscore/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataPath := flag.String("data", "data/leads.json", "JSON 数据文件路径")
	reset := flag.Bool("reset", false, "启动前清空并重新播种示例数据")
	flag.Parse()

	if *reset {
		if err := os.Remove(*dataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Fatalf("重置数据失败: %v", err)
		}
	}

	st, err := store.Open(*dataPath)
	if err != nil {
		log.Fatalf("打开数据文件失败: %v", err)
	}
	svc := service.New(st)

	if len(svc.ListLeads()) == 0 {
		if err := seedAll(svc); err != nil {
			log.Fatalf("播种示例数据失败: %v", err)
		}
		log.Println("已写入示例线索数据")
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("线索评分服务已启动: http://localhost%s", *addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("优雅关闭失败: %v", err)
	}
	fmt.Println("服务已停止")
}

func seedAll(svc *service.Service) error {
	for _, sl := range seed.Leads() {
		_, err := svc.Create(service.CreateInput{
			Company:     sl.Company,
			ContactName: sl.ContactName,
			Email:       sl.Email,
			Phone:       sl.Phone,
			Attributes:  sl.Attributes,
			Sources:     sl.Sources,
			Operator:    "system",
		})
		if err != nil {
			return err
		}
	}
	return nil
}
