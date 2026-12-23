package ops

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"alter/internal/platform/config"
)

// The layout of a backup: every object under objects/, described by one line each in
// objects.jsonl.
const (
	objectsDir  = "objects"
	objectsList = "objects.jsonl"
)

type object struct {
	Key    string `json:"key"`
	Type   string `json:"type"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Bucket copies the stored files of one bucket to and from a folder.
type Bucket struct {
	name, region string
	c            *minio.Client
}

// OpenBucket makes no request. virtual puts the bucket in the host name instead of the
// path, which some services require.
func OpenBucket(cfg config.S3, virtual bool) (*Bucket, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("S3_ENDPOINT must be an http or https URL")
	}
	if cfg.Bucket == "" {
		return nil, errors.New("S3_BUCKET is required")
	}
	style := minio.BucketLookupPath
	if virtual {
		style = minio.BucketLookupDNS
	}
	opt := &minio.Options{Creds: credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: u.Scheme == "https", Region: cfg.Region, BucketLookup: style}
	if prefix := strings.TrimRight(u.Path, "/"); prefix != "" {
		opt.Transport = behind(prefix)
	}
	c, err := minio.New(u.Host, opt)
	if err != nil {
		return nil, errors.New("S3_ENDPOINT is not usable")
	}
	return &Bucket{name: cfg.Bucket, region: cfg.Region, c: c}, nil
}

// behind adds the path of a gateway that strips it again, as /files does locally. The
// signature covers the path without it.
type behind string

func (p behind) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Path = string(p) + r.URL.Path
	if r.URL.RawPath != "" {
		r.URL.RawPath = string(p) + r.URL.RawPath
	}
	return http.DefaultTransport.RoundTrip(r)
}

func reachable(ctx context.Context, cfg config.S3) error {
	b, err := OpenBucket(cfg, os.Getenv("S3_URL_STYLE") == "virtual")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ok, err := b.c.BucketExists(ctx, b.name)
	if err == nil && !ok {
		err = errors.New("the bucket does not exist")
	}
	return err
}

// Save copies every object to dir and returns how many. Files are readable by their
// owner only.
func (b *Bucket) Save(ctx context.Context, dir string) (n int, size int64, err error) {
	list, err := os.OpenFile(filepath.Join(dir, objectsList), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, 0, err
	}
	defer list.Close()
	if err := os.Mkdir(filepath.Join(dir, objectsDir), 0o700); err != nil {
		return 0, 0, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	enc := json.NewEncoder(list)
	for o := range b.c.ListObjects(ctx, b.name, minio.ListObjectsOptions{Recursive: true}) {
		if o.Err != nil {
			return n, size, fmt.Errorf("list files: %w", o.Err)
		}
		path, err := inside(dir, o.Key)
		if err != nil {
			return n, size, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return n, size, err
		}
		got, err := b.fetch(ctx, o.Key, path)
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			os.Remove(path) // a member deleted it a moment ago
			continue
		}
		if err != nil {
			return n, size, fmt.Errorf("copy a file: %w", err)
		}
		if err := enc.Encode(got); err != nil {
			return n, size, err
		}
		n, size = n+1, size+got.Size
	}
	return n, size, list.Sync()
}

func (b *Bucket) fetch(ctx context.Context, key, path string) (object, error) {
	src, err := b.c.GetObject(ctx, b.name, key, minio.GetObjectOptions{})
	if err != nil {
		return object{}, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return object{}, err
	}
	dst, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return object{}, err
	}
	defer dst.Close()
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(dst, sum), src)
	if err != nil {
		return object{}, err
	}
	return object{Key: key, Type: info.ContentType, Size: size, SHA256: hex.EncodeToString(sum.Sum(nil))}, dst.Close()
}

// Empty reports whether nothing is stored. A bucket that does not exist is empty.
func (b *Bucket) Empty(ctx context.Context) (bool, error) {
	ok, err := b.c.BucketExists(ctx, b.name)
	if err != nil || !ok {
		return err == nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for o := range b.c.ListObjects(ctx, b.name, minio.ListObjectsOptions{Recursive: true, MaxKeys: 1}) {
		return false, o.Err
	}
	return true, nil
}

// Load stores a saved folder in the bucket, creating the bucket when it is missing. It
// checks every file against its recorded checksum before it stores the first. It never
// removes an object.
func (b *Bucket) Load(ctx context.Context, dir string) (int, error) {
	list, err := readList(dir)
	if err != nil {
		return 0, err
	}
	bodies := func(yield func(i int, o object, body []byte) error) error {
		for i, o := range list {
			path, err := inside(dir, o.Key)
			if err != nil {
				return err
			}
			body, err := os.ReadFile(path) // a stored file is a photo of at most 5 MB
			if err != nil {
				return err
			}
			if err := yield(i, o, body); err != nil {
				return err
			}
		}
		return nil
	}
	if err := bodies(func(i int, o object, body []byte) error {
		if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != o.SHA256 {
			return fmt.Errorf("file %d of the backup is damaged: its checksum differs", i+1)
		}
		return nil
	}); err != nil {
		return 0, err
	}
	ok, err := b.c.BucketExists(ctx, b.name)
	if err != nil {
		return 0, err
	}
	if !ok {
		if err := b.c.MakeBucket(ctx, b.name, minio.MakeBucketOptions{Region: b.region}); err != nil {
			return 0, fmt.Errorf("create the bucket: %w", err)
		}
	}
	n := 0
	err = bodies(func(_ int, o object, body []byte) error {
		if _, err := b.c.PutObject(ctx, b.name, o.Key, bytes.NewReader(body), o.Size, minio.PutObjectOptions{ContentType: o.Type}); err != nil {
			return fmt.Errorf("store a file: %w", err)
		}
		n++
		return nil
	})
	return n, err
}

// Check downloads every object and compares it with the saved list. It returns how many
// are the same and an error unless the bucket holds exactly the saved files.
func (b *Bucket) Check(ctx context.Context, dir string) (same int, err error) {
	list, err := readList(dir)
	if err != nil {
		return 0, err
	}
	want := map[string]object{}
	for _, o := range list {
		want[o.Key] = o
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	extra, different := 0, 0
	for o := range b.c.ListObjects(ctx, b.name, minio.ListObjectsOptions{Recursive: true}) {
		if o.Err != nil {
			return same, o.Err
		}
		saved, ok := want[o.Key]
		if !ok {
			extra++
			continue
		}
		delete(want, o.Key)
		src, err := b.c.GetObject(ctx, b.name, o.Key, minio.GetObjectOptions{})
		if err != nil {
			return same, err
		}
		sum := sha256.New()
		_, err = io.Copy(sum, src)
		info, statErr := src.Stat()
		src.Close()
		if err := errors.Join(err, statErr); err != nil {
			return same, err
		}
		if hex.EncodeToString(sum.Sum(nil)) != saved.SHA256 || info.ContentType != saved.Type {
			different++
			continue
		}
		same++
	}
	if len(want)+extra+different > 0 {
		return same, fmt.Errorf("files differ from the backup: %d the same, %d missing, %d different, %d not in the backup", same, len(want), different, extra)
	}
	return same, nil
}

func readList(dir string) ([]object, error) {
	f, err := os.Open(filepath.Join(dir, objectsList))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []object
	for lines := bufio.NewScanner(f); ; {
		if !lines.Scan() {
			return out, lines.Err()
		}
		var o object
		if err := json.Unmarshal(lines.Bytes(), &o); err != nil {
			return nil, errors.New(objectsList + " is damaged")
		}
		out = append(out, o)
	}
}

// inside refuses a key that would leave the folder.
func inside(dir, key string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(key)) {
		return "", errors.New("an object has a name that is not a safe file name")
	}
	return filepath.Join(dir, objectsDir, filepath.FromSlash(key)), nil
}
