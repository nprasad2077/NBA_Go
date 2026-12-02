package cache

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurgeZoneEverything_Success(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true,"errors":[],"messages":[],"result":{"id":"test-zone"}}`))
	}))
	defer srv.Close()

	err := purgeZoneEverything(context.Background(), srv.Client(), srv.URL, "test-zone", "test-token")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/zones/test-zone/purge_cache", gotPath)
	assert.Equal(t, "Bearer test-token", gotAuth)
	assert.JSONEq(t, `{"purge_everything":true}`, gotBody)
}

func TestPurgeZoneEverything_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
	}))
	defer srv.Close()

	err := purgeZoneEverything(context.Background(), srv.Client(), srv.URL, "test-zone", "bad-token")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
	assert.Contains(t, err.Error(), "Authentication error")
}

func TestPurgeCloudflareCache_SkipsWithoutToken(t *testing.T) {
	t.Setenv("CF_PURGE_ON_IMPORT", "")
	t.Setenv("CF_PURGE_API_TOKEN", "")
	t.Setenv("CF_API_TOKEN", "")

	err := PurgeCloudflareCache(context.Background())
	assert.NoError(t, err)
}

func TestPurgeCloudflareCache_SkipsWhenDisabled(t *testing.T) {
	t.Setenv("CF_PURGE_ON_IMPORT", "false")
	t.Setenv("CF_PURGE_API_TOKEN", "dummy-token")

	err := PurgeCloudflareCache(context.Background())
	assert.NoError(t, err)
}
