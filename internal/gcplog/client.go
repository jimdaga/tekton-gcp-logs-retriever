package gcplog

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/logging"
	"cloud.google.com/go/logging/logadmin"
	"google.golang.org/api/iterator"
)

const maxLogEntries = 1000 // Safety limit to prevent memory exhaustion (reduced to minimize API calls)
const cacheTTL = 10 * time.Minute // Cache duration for log entries (increased to reduce API load)

// Client wraps the GCP logging client with application-specific methods
type Client struct {
	adminClient *logadmin.Client
	projectID   string
	cache       *Cache
}

// NewClient creates a new GCP logging client
func NewClient(ctx context.Context, projectID string) (*Client, error) {
	adminClient, err := logadmin.NewClient(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCP logging admin client: %w", err)
	}

	return &Client{
		adminClient: adminClient,
		projectID:   projectID,
		cache:       NewCache(cacheTTL),
	}, nil
}

// Close closes the underlying GCP logging client
func (c *Client) Close() error {
	if c.adminClient != nil {
		return c.adminClient.Close()
	}
	return nil
}

// QueryLogs retrieves log entries from Google Cloud Logging based on the filter
func (c *Client) QueryLogs(ctx context.Context, namespace, pod, container, startTime, completionTime string) ([]*logging.Entry, error) {
	// Generate cache key
	cacheKey := generateCacheKey(namespace, pod, container, startTime, completionTime)

	// Check cache first
	if cachedEntries, found := c.cache.Get(cacheKey); found {
		return cachedEntries, nil
	}

	// Not in cache, query GCP with retry logic
	entries, err := c.queryLogsWithRetry(ctx, namespace, pod, container, startTime, completionTime, 3)
	if err != nil {
		return nil, err
	}

	// Cache the results
	c.cache.Set(cacheKey, entries)

	return entries, nil
}

// queryLogsWithRetry queries GCP Logging with exponential backoff retry
func (c *Client) queryLogsWithRetry(ctx context.Context, namespace, pod, container, startTime, completionTime string, maxRetries int) ([]*logging.Entry, error) {
	filter := BuildLogFilter(namespace, pod, container, startTime, completionTime)

	var entries []*logging.Entry
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		// Create iterator with filter and larger page size to reduce API calls
		// PageSize controls how many entries are fetched per API call
		iter := c.adminClient.Entries(ctx,
			logadmin.Filter(filter),
			logadmin.NewestFirst(),
		)

		entries = nil // Reset entries for retry
		fetchedCount := 0

		// Iterate through all entries
		for fetchedCount < maxLogEntries {
			entry, err := iter.Next()
			if err == iterator.Done {
				break
			}
			if err != nil {
				lastErr = err
				// Check if it's a rate limit error
				if isRateLimitError(err) && attempt < maxRetries-1 {
					// Wait with exponential backoff (increasing: 3s, 7s, 15s)
					backoff := time.Duration((1<<uint(attempt+1))-1) * 2 * time.Second
					time.Sleep(backoff)
					break // Break inner loop to retry
				}
				return nil, fmt.Errorf("failed to iterate log entries: %w", err)
			}
			entries = append(entries, entry)
			fetchedCount++
		}

		// If we got here without hitting rate limit, we're done
		if lastErr == nil || !isRateLimitError(lastErr) {
			break
		}
	}

	// Reverse the entries to get chronological order (oldest first)
	reverseEntries(entries)

	return entries, nil
}

// isRateLimitError checks if an error is a rate limit error
func isRateLimitError(err error) bool {
	if err == nil {
		return false
	}
	errMsg := err.Error()
	return strings.Contains(errMsg, "ResourceExhausted") ||
	       strings.Contains(errMsg, "RATE_LIMIT_EXCEEDED") ||
	       strings.Contains(errMsg, "Quota exceeded")
}

// BuildLogFilter constructs a GCP Logging filter string for k8s_container logs
func BuildLogFilter(namespace, pod, container, startTime, completionTime string) string {
	// Start with basic k8s_container filter
	filter := `resource.type="k8s_container"`

	// Add namespace filter
	if namespace != "" {
		filter += fmt.Sprintf("\nresource.labels.namespace_name=\"%s\"", namespace)
	}

	// Add pod filter - use contains (:) instead of exact match (=) for flexibility
	if pod != "" {
		filter += fmt.Sprintf("\nresource.labels.pod_name:\"%s\"", pod)
	}

	// Add container filter
	if container != "" {
		filter += fmt.Sprintf("\nresource.labels.container_name=\"%s\"", container)
	}

	// Add timestamp filters if provided
	if startTime != "" {
		if ts, err := time.Parse(time.RFC3339, startTime); err == nil {
			filter += fmt.Sprintf("\ntimestamp>=\"%s\"", ts.Format(time.RFC3339))
		}
	}

	if completionTime != "" {
		if ts, err := time.Parse(time.RFC3339, completionTime); err == nil {
			filter += fmt.Sprintf("\ntimestamp<=\"%s\"", ts.Format(time.RFC3339))
		}
	}

	return filter
}

// reverseEntries reverses the slice of log entries in place
func reverseEntries(entries []*logging.Entry) {
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
}
