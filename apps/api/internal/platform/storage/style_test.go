package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/platform/config"
)

// anyHost sends every request to one local server, because the name of a
// virtual-hosted bucket has no address here. The server still sees the real name.
type anyHost struct{ to *url.URL }

func (a anyHost) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Host = r.URL.Host
	r.URL.Scheme, r.URL.Host = a.to.Scheme, a.to.Host
	return http.DefaultTransport.RoundTrip(r)
}

func TestURLStyles(t *testing.T) {
	t.Parallel()
	owner := uuid.New()
	old, recent := "members/"+owner.String()+"/photo/old.jpg", "members/"+owner.String()+"/photo/new.jpg"
	for _, tc := range []struct {
		virtual     bool
		host, start string
	}{{false, "s3.example", "/pictures/"}, {true, "pictures.s3.example", "/"}} {
		var mu sync.Mutex
		var deleted, wrong []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			key, ok := strings.CutPrefix(r.URL.Path, tc.start)
			if r.Host != tc.host || !ok {
				wrong = append(wrong, r.Method+" "+r.Host+r.URL.Path)
			}
			switch r.Method {
			case http.MethodDelete:
				deleted = append(deleted, key)
				w.WriteHeader(204)
			case http.MethodPut:
				io.Copy(io.Discard, r.Body)
				w.Header().Set("ETag", `"x"`)
			case http.MethodGet:
				w.Header().Set("Content-Type", "application/xml")
				fmt.Fprintf(w, `<ListBucketResult><Contents><Key>%s</Key><LastModified>2026-01-01T00:00:00Z</LastModified></Contents>
					<Contents><Key>%s</Key><LastModified>2026-01-03T00:00:00Z</LastModified></Contents></ListBucketResult>`, old, recent)
			}
		}))
		defer server.Close()
		to, _ := url.Parse(server.URL)
		f, err := open(config.S3{Endpoint: "https://s3.example", PublicURL: "https://s3.example", Region: "auto", Bucket: "pictures",
			AccessKey: "a", SecretKey: "s", Virtual: tc.virtual}, anyHost{to})
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		up, err := f.NewUpload(ctx, owner, Photo, "image/png", 10)
		if err != nil || !strings.HasPrefix(up.URL, "https://"+tc.host+tc.start+"members/") {
			t.Errorf("upload address %q %v", up.URL, err)
		}
		if down, err := f.URL(ctx, old); err != nil || !strings.HasPrefix(down, "https://"+tc.host+tc.start+old+"?") {
			t.Errorf("download address %q %v", down, err)
		}
		n, err := f.Unused(ctx, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), func(keys []string) ([]string, error) { return keys, nil })
		if err != nil || n != 1 || !slices.Equal(deleted, []string{old}) {
			t.Errorf("virtual %v: %d %v %v", tc.virtual, n, deleted, err)
		}
		if err := f.DeleteOwner(ctx, owner); err != nil || len(deleted) != 3 {
			t.Errorf("virtual %v: %v %v", tc.virtual, deleted, err)
		}
		if len(wrong) > 0 {
			t.Errorf("virtual %v: wrong address %v", tc.virtual, wrong)
		}
	}
}

func TestVirtualBucketBrowserProxy(t *testing.T) {
	const proxy = "https://app.example/files"
	f, err := New(config.S3{
		Endpoint: "https://s3.example", PublicURL: "https://s3.example", BrowserURL: proxy,
		Region: "auto", Bucket: "pictures", Virtual: true, AccessKey: "a", SecretKey: "s",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	up, err := f.NewUpload(ctx, uuid.New(), Photo, "image/png", 10)
	if err != nil {
		t.Fatal(err)
	}
	down, err := f.URL(ctx, up.Key)
	if err != nil {
		t.Fatal(err)
	}
	for method, raw := range map[string]string{"PUT": up.URL, "GET": down} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Host != "app.example" || u.Path != "/files/"+up.Key {
			t.Fatalf("%s link must use the proxy and virtual bucket path", method)
		}
		if u.Query().Get("X-Amz-Signature") == "" || !strings.Contains(u.Query().Get("X-Amz-SignedHeaders"), "host") {
			t.Fatalf("%s link is missing its signed host or signature", method)
		}
	}

	// A request forwarded by the gateway must reproduce the original signed URL.
	signed, err := f.signer.PresignedGetObject(ctx, f.bucket, "members/photo +%?.png", downloadLife, nil)
	if err != nil {
		t.Fatal(err)
	}
	forwarded := "https://pictures.s3.example" + strings.TrimPrefix(f.public(signed), proxy)
	if forwarded != signed.String() {
		t.Fatal("proxy rewrite changed the signed host, escaped path or query")
	}
}
