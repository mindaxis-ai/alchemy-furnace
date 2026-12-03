package updater

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestDownloadRetriesTruncatedReleaseAsset(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "8")
		if attempts.Add(1) == 1 {
			_, _ = io.WriteString(w, "partial")
			return
		}
		_, _ = io.WriteString(w, "complete")
	}))
	defer server.Close()
	dst := filepath.Join(t.TempDir(), "update.zip")
	if err := Download(context.Background(), Asset{URL: server.URL, Size: 8}, dst, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "complete" || attempts.Load() != 2 {
		t.Fatalf("download = %q, err = %v, attempts = %d", got, err, attempts.Load())
	}
}
