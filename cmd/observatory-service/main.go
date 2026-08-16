package main

import (
	"log"
	"net/http"
	"os"

	"observatory-filter-service/internal/clock"
	"observatory-filter-service/internal/httpapi"
	"observatory-filter-service/internal/service"
	"observatory-filter-service/internal/storage"
)

func main() {
	store := storage.NewMemoryStore()
	clk := clock.RealClock{}
	svc := service.NewService(store, clk)
	handler := httpapi.NewHandler(svc)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("天文台滤光片服务启动，监听端口 %s", port)
	if err := http.ListenAndServe(":"+port, handler); err != nil {
		log.Fatal(err)
	}
}
