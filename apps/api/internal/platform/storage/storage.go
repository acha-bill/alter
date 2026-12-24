// Package storage keeps member files in a private S3 bucket. Browsers upload and
// download directly with short-lived signed URLs; nothing is ever public.
package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"alter/internal/platform/config"
	"alter/internal/platform/httpx"
)

const (
	uploadLife   = 5 * time.Minute
	downloadLife = 10 * time.Minute
)

// Kind describes one sort of upload and its limits.
type Kind struct {
	Name    string            // path segment, such as "photo"
	MaxSize int64             // bytes
	Types   map[string]string // allowed content type to file extension
}

// Photo is a profile photo. The types are ones a browser never runs as a page.
var Photo = Kind{Name: "photo", MaxSize: 5 << 20, Types: map[string]string{
	"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}}

var errNoFile = httpx.NotFound("We could not find that file. Upload it again.")

type Files struct {
	bucket     string
	server     *minio.Client // reads, keeps and deletes
	signer     *minio.Client // signs URLs for the public address; makes no requests
	prefix     string        // public path in front of the bucket
	browserURL string        // optional proxy base, including the prefix stripped by the gateway
}

// New makes no network request.
func New(cfg config.S3) (*Files, error) {
	return open(cfg, nil)
}

func open(cfg config.S3, transport http.RoundTripper) (*Files, error) {
	server, _, err := Client(cfg, cfg.Endpoint, transport)
	if err != nil {
		return nil, fmt.Errorf("S3_ENDPOINT: %w", err)
	}
	signer, prefix, err := Client(cfg, cfg.PublicURL, transport)
	if err != nil {
		return nil, fmt.Errorf("S3_PUBLIC_URL: %w", err)
	}
	return &Files{bucket: cfg.Bucket, server: server, signer: signer, prefix: prefix, browserURL: cfg.BrowserURL}, nil
}

// Client connects to an endpoint, which may be behind a proxy that strips a path
// prefix. Storage sees the path without the prefix, so the signature is made
// without it and the prefix, which is also returned, is added afterwards. A nil
// transport means the usual one.
func Client(cfg config.S3, endpoint string, transport http.RoundTripper) (*minio.Client, string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, "", err
	}
	opt := &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure:       u.Scheme == "https",
		Region:       cfg.Region, // set, so signing never needs a lookup
		BucketLookup: minio.BucketLookupPath,
		Transport:    transport,
	}
	if cfg.Virtual {
		opt.BucketLookup = minio.BucketLookupDNS
	}
	prefix := strings.TrimRight(u.Path, "/")
	if prefix != "" {
		if transport == nil {
			transport = http.DefaultTransport
		}
		opt.Transport = prefixed{prefix, transport}
	}
	c, err := minio.New(u.Host, opt)
	return c, prefix, err
}

type prefixed struct {
	prefix string
	next   http.RoundTripper
}

func (p prefixed) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Path = p.prefix + r.URL.Path
	if r.URL.RawPath != "" {
		r.URL.RawPath = p.prefix + r.URL.RawPath
	}
	return p.next.RoundTrip(r)
}

// Upload tells a browser how to send one file: PUT the bytes to URL with exactly
// these headers. It matches the response of POST /v1/me/photo.
type Upload struct {
	URL     string            `json:"url"`
	Key     string            `json:"key"`
	Headers map[string]string `json:"headers"`
}

// NewUpload signs an upload for owner. The type and exact size are part of the
// signature, so storage refuses anything else.
func (f *Files) NewUpload(ctx context.Context, owner uuid.UUID, kind Kind, contentType string, size int64) (Upload, error) {
	ext, ok := kind.Types[contentType]
	if !ok {
		return Upload{}, httpx.Invalid("That kind of file is not supported. Choose a JPEG, PNG or WebP image.")
	}
	if size < 1 || size > kind.MaxSize {
		return Upload{}, httpx.Invalid(fmt.Sprintf("Choose a file smaller than %d MB.", kind.MaxSize>>20))
	}
	key := ownerPrefix(owner) + kind.Name + "/" + uuid.NewString() + "." + ext
	u, err := f.signer.PresignHeader(ctx, http.MethodPut, f.bucket, key, uploadLife, nil, http.Header{
		"Content-Type":   {contentType},
		"Content-Length": {strconv.FormatInt(size, 10)},
	})
	if err != nil {
		return Upload{}, err
	}
	// Browsers set Content-Length themselves and refuse to let a script do it.
	return Upload{URL: f.public(u), Key: key, Headers: map[string]string{"Content-Type": contentType}}, nil
}

// Confirm checks that owner uploaded key and that the stored file respects kind,
// and returns the key to save. Call it before saving a key that came from a
// client. Another member's key gets the same 404 as a missing file.
//
// The bytes are read, because the upload only declared what they are. What is kept
// is a copy without hidden details, such as where a photo was taken, under a key
// that the upload link cannot change. The caller deletes the uploaded file.
func (f *Files) Confirm(ctx context.Context, owner uuid.UUID, kind Kind, key string) (string, error) {
	if !strings.HasPrefix(key, ownerPrefix(owner)+kind.Name+"/") || strings.Contains(key, "..") {
		return "", errNoFile
	}
	o, err := f.server.GetObject(ctx, f.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return "", fmt.Errorf("storage: read file: %w", err)
	}
	defer o.Close()
	raw, err := io.ReadAll(io.LimitReader(o, kind.MaxSize+1))
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return "", errNoFile
	}
	if err != nil {
		return "", fmt.Errorf("storage: read file: %w", err)
	}
	picture, contentType := clean(raw)
	ext, ok := kind.Types[contentType]
	if !ok || int64(len(raw)) > kind.MaxSize {
		return "", httpx.Invalid("That file cannot be used. Choose another one.")
	}
	kept := ownerPrefix(owner) + kind.Name + "/" + uuid.NewString() + "." + ext
	if _, err := f.server.PutObject(ctx, f.bucket, kept, bytes.NewReader(picture), int64(len(picture)), minio.PutObjectOptions{ContentType: contentType}); err != nil {
		return "", fmt.Errorf("storage: keep file: %w", err)
	}
	return kept, nil
}

// URL signs a short-lived download. It does not check permissions: the caller
// decides first whether this member may see the file, every time.
func (f *Files) URL(ctx context.Context, key string) (string, error) {
	return f.url(ctx, key, downloadLife)
}

func (f *Files) url(ctx context.Context, key string, life time.Duration) (string, error) {
	u, err := f.signer.PresignedGetObject(ctx, f.bucket, key, life, nil)
	if err != nil {
		return "", err
	}
	return f.public(u), nil
}

// Delete removes one file. Deleting a missing file succeeds.
func (f *Files) Delete(ctx context.Context, key string) error {
	return f.server.RemoveObject(ctx, f.bucket, key, minio.RemoveObjectOptions{})
}

// DeleteOwner removes every file of a deleted account. It is safe to repeat.
func (f *Files) DeleteOwner(ctx context.Context, owner uuid.UUID) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // ends the listing if a removal fails
	for o := range f.server.ListObjects(ctx, f.bucket, minio.ListObjectsOptions{Prefix: ownerPrefix(owner), Recursive: true}) {
		if o.Err != nil {
			return o.Err
		}
		if err := f.Delete(ctx, o.Key); err != nil {
			return err
		}
	}
	return nil
}

// Unused removes files that nobody needs, such as an upload that was never
// confirmed, and returns how many. Files stored since before are left alone.
// choose receives the keys of the older ones and returns those to delete.
func (f *Files) Unused(ctx context.Context, before time.Time, choose func(keys []string) ([]string, error)) (int, error) {
	list, cancel := context.WithCancel(ctx)
	defer cancel()
	var old []string
	for o := range f.server.ListObjects(list, f.bucket, minio.ListObjectsOptions{Prefix: "members/", Recursive: true}) {
		if o.Err != nil {
			return 0, fmt.Errorf("storage: list files: %w", o.Err)
		}
		if o.LastModified.Before(before) {
			old = append(old, o.Key)
		}
	}
	unused, err := choose(old)
	if err != nil {
		return 0, err
	}
	for n, key := range unused {
		if err := f.Delete(ctx, key); err != nil {
			return n, fmt.Errorf("storage: delete file: %w", err)
		}
	}
	return len(unused), nil
}

// Owner returns the member whose file key is.
func Owner(key string) (uuid.UUID, bool) {
	part := strings.Split(key, "/")
	if len(part) < 3 || part[0] != "members" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(part[1])
	return id, err == nil
}

func (f *Files) public(u *url.URL) string {
	if f.browserURL != "" {
		// The gateway restores the signed Host and removes its prefix. Keep
		// the escaped object path and signed query exactly as MinIO sent them.
		return f.browserURL + u.RequestURI()
	}
	v := *u
	v.Path = f.prefix + v.Path
	if v.RawPath != "" {
		v.RawPath = f.prefix + v.RawPath
	}
	return v.String()
}

func ownerPrefix(owner uuid.UUID) string { return "members/" + owner.String() + "/" }
