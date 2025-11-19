package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/jimdaga/tekton-gcp-logs-retriever/internal/gcplog"
	"github.com/jimdaga/tekton-gcp-logs-retriever/internal/handlers"
)

func main() {
	// Parse environment variables
	projectID := os.Getenv("GCP_PROJECT_ID")
	if projectID == "" {
		log.Fatal("GCP_PROJECT_ID environment variable is required")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}

	// Create logger
	logger := log.New(os.Stdout, "[tekton-logs] ", log.LstdFlags)
	logger.Printf("Starting Tekton GCP Logs Retriever")
	logger.Printf("Project ID: %s", projectID)
	logger.Printf("Port: %s", port)
	logger.Printf("Log Level: %s", logLevel)

	// Initialize Google Cloud Logging client
	ctx := context.Background()
	gcpClient, err := gcplog.NewClient(ctx, projectID)
	if err != nil {
		logger.Fatalf("Failed to create GCP Logging client: %v", err)
	}
	defer gcpClient.Close()

	logger.Printf("Successfully initialized GCP Logging client")

	// Create handler
	handler := handlers.NewLogsHandler(gcpClient, logger)

	// Set up HTTP router
	router := mux.NewRouter()
	// Primary route with /logs prefix (recommended)
	router.HandleFunc("/logs/{namespace}/{pod}/{container}", handler.GetLogs).Methods("GET")
	// Alternative route without /logs prefix (for Tekton Dashboard compatibility)
	router.HandleFunc("/{namespace}/{pod}/{container}", handler.GetLogs).Methods("GET")
	router.HandleFunc("/health", handler.HealthCheck).Methods("GET")
	router.HandleFunc("/ready", handler.ReadinessCheck).Methods("GET")

	// Create HTTP server
	server := &http.Server{
		Addr:         fmt.Sprintf(":%s", port),
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		logger.Printf("HTTP server listening on port %s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("Server failed: %v", err)
		}
	}()

	// Wait for interrupt signal for graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Printf("Shutting down server...")

	// Graceful shutdown with 30 second timeout
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Fatalf("Server forced to shutdown: %v", err)
	}

	logger.Printf("Server stopped gracefully")
}
