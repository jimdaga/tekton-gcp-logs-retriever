package formatter

import (
	"encoding/json"
	"fmt"
	"time"

	"cloud.google.com/go/logging"
)

// FormatLogEntry formats a logging entry into the expected text format.
// Format: <timestamp> ::<level>::<message>
func FormatLogEntry(entry *logging.Entry) string {
	timestamp := entry.Timestamp.Format(time.RFC3339)
	level := severityToLevel(entry.Severity)
	message := extractMessage(entry.Payload)

	if level != "" {
		return fmt.Sprintf("%s ::%s::%s", timestamp, level, message)
	}
	return fmt.Sprintf("%s %s", timestamp, message)
}

// severityToLevel maps GCP logging severity to Tekton Dashboard log levels
func severityToLevel(severity logging.Severity) string {
	switch severity {
	case logging.Debug:
		return "debug"
	case logging.Info, logging.Notice:
		return "info"
	case logging.Warning:
		return "warning"
	case logging.Error, logging.Critical, logging.Alert, logging.Emergency:
		return "error"
	default:
		return ""
	}
}

// extractMessage extracts the message from various payload types
func extractMessage(payload interface{}) string {
	switch v := payload.(type) {
	case string:
		// TextPayload - return as-is
		return v
	case map[string]interface{}:
		// JsonPayload - try to extract message field
		if msg, ok := v["message"]; ok {
			return fmt.Sprintf("%v", msg)
		}
		// Fall back to JSON representation
		jsonBytes, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(jsonBytes)
	default:
		// Unknown payload type
		return fmt.Sprintf("%v", payload)
	}
}
