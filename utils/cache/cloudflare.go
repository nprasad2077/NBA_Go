package cache

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	defaultCloudflareAPIBase = "https://api.cloudflare.com/client/v4"
	defaultZoneID            = "7d69da33a55de2d30a9e68fef097d8d9"
)

type purgeResponse struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
}

// PurgeCloudflareCache clears all cached assets for the configured Cloudflare zone
// after an ETL import completes. Set CF_PURGE_ON_IMPORT=false to opt out.
func PurgeCloudflareCache(ctx context.Context) error {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("CF_PURGE_ON_IMPORT")), "false") {
		slog.Info("Skipping Cloudflare cache purge (CF_PURGE_ON_IMPORT=false)")
		return nil
	}

	token := strings.TrimSpace(os.Getenv("CF_PURGE_API_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("CF_API_TOKEN"))
	}
	if token == "" {
		slog.Warn("Skipping Cloudflare cache purge: CF_PURGE_API_TOKEN / CF_API_TOKEN not set")
		return nil
	}

	zoneID := strings.TrimSpace(os.Getenv("CF_ZONE_ID"))
	if zoneID == "" {
		zoneID = defaultZoneID
	}

	client := &http.Client{Timeout: 15 * time.Second}
	return purgeZoneEverything(ctx, client, defaultCloudflareAPIBase, zoneID, token)
}

func purgeZoneEverything(ctx context.Context, client *http.Client, apiBase, zoneID, token string) error {
	endpoint := fmt.Sprintf("%s/zones/%s/purge_cache", strings.TrimRight(apiBase, "/"), zoneID)
	payload := []byte(`{"purge_everything":true}`)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create Cloudflare purge request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send Cloudflare purge request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read Cloudflare purge response: %w", err)
	}

	var parsed purgeResponse
	_ = json.Unmarshal(body, &parsed)

	if resp.StatusCode >= 300 || !parsed.Success {
		var errMsgs []string
		for _, e := range parsed.Errors {
			errMsgs = append(errMsgs, fmt.Sprintf("%d: %s", e.Code, e.Message))
		}
		if len(errMsgs) > 0 {
			return fmt.Errorf("Cloudflare purge failed (status %d): %s", resp.StatusCode, strings.Join(errMsgs, "; "))
		}
		return fmt.Errorf("Cloudflare purge failed (status %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	slog.Info("Cloudflare cache purged successfully", "zone_id", zoneID)
	return nil
}
