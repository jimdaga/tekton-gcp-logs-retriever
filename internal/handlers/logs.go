package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/jimdaga/tekton-gcp-logs-retriever/internal/formatter"
	"github.com/jimdaga/tekton-gcp-logs-retriever/internal/gcplog"
)

// LogsHandler handles log retrieval requests
type LogsHandler struct {
	gcpClient *gcplog.Client
	logger    *log.Logger
}

// NewLogsHandler creates a new LogsHandler instance
func NewLogsHandler(gcpClient *gcplog.Client, logger *log.Logger) *LogsHandler {
	return &LogsHandler{
		gcpClient: gcpClient,
		logger:    logger,
	}
}

// GetLogs handles GET /logs/{namespace}/{pod}/{container} requests
func (h *LogsHandler) GetLogs(w http.ResponseWriter, r *http.Request) {
	// Extract path parameters
	vars := mux.Vars(r)
	namespace := vars["namespace"]
	pod := vars["pod"]
	container := vars["container"]

	// Extract query parameters
	startTime := r.URL.Query().Get("startTime")
	completionTime := r.URL.Query().Get("completionTime")

	// Log the request
	h.logger.Printf("Request: namespace=%s, pod=%s, container=%s, startTime=%s, completionTime=%s",
		namespace, pod, container, startTime, completionTime)

	// Validate required parameters
	if namespace == "" || pod == "" || container == "" {
		h.logger.Printf("Error: Missing required parameters")
		http.Error(w, "Missing required parameters: namespace, pod, and container are required", http.StatusBadRequest)
		return
	}

	// Check if client is initialized
	if h.gcpClient == nil {
		h.logger.Printf("Error: GCP Logging client not initialized")
		http.Error(w, "Service unavailable: GCP Logging client not initialized", http.StatusServiceUnavailable)
		return
	}

	// Log the GCP filter for debugging
	filter := gcplog.BuildLogFilter(namespace, pod, container, startTime, completionTime)
	h.logger.Printf("GCP filter:\n%s", filter)

	// Query logs with timeout
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	entries, err := h.gcpClient.QueryLogs(ctx, namespace, pod, container, startTime, completionTime)
	if err != nil {
		h.logger.Printf("Error querying logs: %v", err)
		// Return generic error message to user, log details server-side
		http.Error(w, "Failed to retrieve logs from Google Cloud Logging", http.StatusInternalServerError)
		return
	}

	h.logger.Printf("Retrieved %d log entries", len(entries))

	// Set content type
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	// If no logs found, return friendly message
	if len(entries) == 0 {
		fmt.Fprintln(w, "No logs found for the specified criteria")
		h.logger.Printf("No logs found")
		return
	}

	// Write logs line by line
	for _, entry := range entries {
		formattedLog := formatter.FormatLogEntry(entry)
		fmt.Fprintln(w, formattedLog)
	}

	h.logger.Printf("Successfully returned %d log entries", len(entries))
}

// HealthCheck handles GET /health requests
func (h *LogsHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "OK")
}

// ReadinessCheck handles GET /ready requests
func (h *LogsHandler) ReadinessCheck(w http.ResponseWriter, r *http.Request) {
	if h.gcpClient == nil {
		http.Error(w, "Not ready: GCP Logging client not initialized", http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "Ready")
}
