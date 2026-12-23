package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/platform/config"
)

// These tests use the compose stack through the gateway, as a browser does. They
// skip when it is not running, unless TEST_S3=required.
func live(t *testing.T) (*Files, config.S3) {
	t.Helper()
	cfg, err := config.From(func(k string) string {
		return map[string]string{"APP_ENV": config.Test, "S3_ENDPOINT": os.Getenv("TEST_S3_ENDPOINT")}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&http.Client{Timeout: 3 * time.Second}).Get(cfg.S3.Endpoint + "/minio/health/ready")
	if err == nil {
		res.Body.Close()
	}
	if err != nil || res.StatusCode != 200 {
		if os.Getenv("TEST_S3") == "required" {
			t.Fatalf("storage is not reachable at %s: %v", cfg.S3.Endpoint, err)
		}
		t.Skip("storage is not running: docker compose up -d --wait storage gateway")
	}
	f, err := New(cfg.S3)
	if err != nil {
		t.Fatal(err)
	}
	return f, cfg.S3
}

func send(t *testing.T, method, url, contentType string, body []byte) (int, []byte) {
	t.Helper()
	r, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	got, _ := io.ReadAll(res.Body)
	return res.StatusCode, got
}

func TestUploadAndDownload(t *testing.T) {
	f, cfg := live(t)
	ctx := context.Background()
	maya, noah := uuid.New(), uuid.New()
	file := []byte("pretend image bytes")
	up, err := f.NewUpload(ctx, maya, Photo, "image/png", int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.DeleteOwner(ctx, maya) })

	if err := f.Confirm(ctx, maya, Photo, up.Key); err == nil {
		t.Error("a file that was never uploaded was confirmed")
	}
	if s, _ := send(t, "PUT", up.URL, "text/html", file); s != 403 {
		t.Errorf("wrong content type: %d", s)
	}
	if s, _ := send(t, "PUT", up.URL, "image/png", append(file, '!')); s != 403 {
		t.Errorf("wrong size: %d", s)
	}
	if s, b := send(t, "PUT", up.URL, up.Headers["Content-Type"], file); s != 200 {
		t.Fatalf("upload: %d %s", s, b)
	}
	if err := f.Confirm(ctx, maya, Photo, up.Key); err != nil {
		t.Errorf("the owner's file was refused: %v", err)
	}
	if err := f.Confirm(ctx, noah, Photo, up.Key); err == nil {
		t.Error("another member claimed the file")
	}

	link, err := f.URL(ctx, up.Key)
	if err != nil {
		t.Fatal(err)
	}
	if s, b := send(t, "GET", link, "", nil); s != 200 || !bytes.Equal(b, file) {
		t.Errorf("download: %d", s)
	}
	object := cfg.PublicURL + "/" + cfg.Bucket + "/"
	other := strings.Replace(link, maya.String(), noah.String(), 1)
	for name, url := range map[string]string{
		"no signature": object + up.Key, "bucket listing": object, "signature reused for another member": other,
	} {
		if s, _ := send(t, "GET", url, "", nil); s != 403 {
			t.Errorf("%s: %d", name, s)
		}
	}
	if s, _ := send(t, "PUT", link, "", file); s != 403 {
		t.Errorf("a download link accepted an upload: %d", s)
	}

	short, err := f.url(ctx, up.Key, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := send(t, "GET", short, "", nil); s != 200 {
		t.Errorf("fresh link: %d", s)
	}
	time.Sleep(2100 * time.Millisecond)
	if s, _ := send(t, "GET", short, "", nil); s != 403 {
		t.Errorf("expired link: %d", s)
	}

	if err := f.DeleteOwner(ctx, maya); err != nil {
		t.Fatal(err)
	}
	if err := f.Confirm(ctx, maya, Photo, up.Key); err == nil {
		t.Error("the file survived deletion")
	}
}

func TestLimitsNeedNoNetwork(t *testing.T) {
	f, err := New(config.S3{Endpoint: "http://storage:9000", PublicURL: "https://x.example/files", Region: "r", Bucket: "bucket", AccessKey: "a", SecretKey: "s"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, owner := context.Background(), uuid.New()
	for name, tc := range map[string]struct {
		kind string
		size int64
	}{"html": {"text/html", 10}, "svg": {"image/svg+xml", 10}, "empty": {"image/png", 0}, "too big": {"image/png", Photo.MaxSize + 1}} {
		if _, err := f.NewUpload(ctx, owner, Photo, tc.kind, tc.size); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	up, err := f.NewUpload(ctx, owner, Photo, "image/webp", 10)
	if err != nil || !strings.HasPrefix(up.URL, "https://x.example/files/bucket/members/"+owner.String()+"/photo/") {
		t.Fatalf("%q %v", up.URL, err)
	}
}
