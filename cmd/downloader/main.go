package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	"github.com/physicist2018/webkma/internal/config"
	"github.com/physicist2018/webkma/internal/downloader"
	"github.com/physicist2018/webkma/internal/httpserver"
	"github.com/physicist2018/webkma/internal/scheduler"
	"github.com/physicist2018/webkma/internal/storage"
)

func main() {
	// Initialize configuration
	cfg := config.NewConfig()

	// Load .env
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	// Initialize database
	db, err := storage.NewDatabase(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Initialize storage
	ydb := storage.NewYDiskStorage()

	// Initialize downloader
	downloader := downloader.NewDownloader(cfg, db, ydb)

	// Initialize and start scheduler
	sched := scheduler.NewScheduler(cfg, downloader)
	if err := sched.Start(); err != nil {
		log.Fatalf("Failed to start scheduler: %v", err)
	}
	defer sched.Stop()

	// Initialize and start HTTP API server
	server := httpserver.NewAPIServer(db, ydb)
	go func() {
		log.Println("HTTP server started on :8080")
		if err := server.Start(":8080"); err != nil {
			log.Printf("HTTP server error: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down...")
}
