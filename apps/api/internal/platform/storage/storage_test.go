package storage

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"reflect"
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
	file := withSecrets(t, "png")
	up, err := f.NewUpload(ctx, maya, Photo, "image/png", int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.DeleteOwner(ctx, maya) })

	if _, err := f.Confirm(ctx, maya, Photo, up.Key); err == nil {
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
	if _, err := f.Confirm(ctx, maya, Photo, up.Key); err != nil {
		t.Errorf("the owner's file was refused: %v", err)
	}
	if _, err := f.Confirm(ctx, noah, Photo, up.Key); err == nil {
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
	if _, err := f.Confirm(ctx, maya, Photo, up.Key); err == nil {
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

func TestConfirmChecksTheRealBytes(t *testing.T) {
	f, _ := live(t)
	ctx, maya := context.Background(), uuid.New()
	t.Cleanup(func() { f.DeleteOwner(ctx, maya) })
	upload := func(contentType string, b []byte) Upload {
		t.Helper()
		up, err := f.NewUpload(ctx, maya, Photo, contentType, int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		if s, _ := send(t, "PUT", up.URL, contentType, b); s != 200 {
			t.Fatal(s)
		}
		return up
	}
	page := upload("image/png", []byte("<html><script>alert(1)</script></html>"))
	if _, err := f.Confirm(ctx, maya, Photo, page.Key); err == nil {
		t.Error("a web page was accepted as a photo")
	}

	file := withSecrets(t, "jpeg")
	up := upload("image/jpeg", file)
	kept, err := f.Confirm(ctx, maya, Photo, up.Key)
	if err != nil {
		t.Fatal(err)
	}
	// The upload link still works for a few minutes, but not on what was kept.
	if s, _ := send(t, "PUT", up.URL, "image/jpeg", bytes.Repeat([]byte("x"), len(file))); s != 200 || kept == up.Key {
		t.Fatalf("%d %s", s, kept)
	}
	link, err := f.URL(ctx, kept)
	if err != nil {
		t.Fatal(err)
	}
	s, got := send(t, "GET", link, "", nil)
	if _, _, err := image.Decode(bytes.NewReader(got)); s != 200 || err != nil || bytes.Contains(got, []byte(secret)) {
		t.Errorf("%d %v, hidden details kept: %v", s, err, bytes.Contains(got, []byte(secret)))
	}
}

const secret = "GPS 43.5890 -79.6441"

// withSecrets makes a real picture with a hidden note everywhere one can go.
func withSecrets(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	var b bytes.Buffer
	if format == "jpeg" {
		if err := jpeg.Encode(&b, img, nil); err != nil {
			t.Fatal(err)
		}
		out := []byte{0xff, 0xd8}
		for _, m := range []byte{0xe1, 0xe2, 0xed, 0xfe} {
			out = append(out, 0xff, m, 0, byte(len(secret)+2))
			out = append(out, secret...)
		}
		return append(append(out, b.Bytes()[2:]...), secret...)
	}
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	chunk := func(name string) []byte {
		body := append([]byte(name), secret...)
		out := binary.BigEndian.AppendUint32(nil, uint32(len(secret)))
		return binary.BigEndian.AppendUint32(append(out, body...), crc32.ChecksumIEEE(body))
	}
	const header = 8 + 25 // the signature and IHDR
	out := append([]byte(nil), b.Bytes()[:header]...)
	for _, name := range []string{"eXIf", "tEXt", "iTXt", "zTXt"} {
		out = append(out, chunk(name)...)
	}
	return append(append(out, b.Bytes()[header:]...), secret...)
}

func webp(chunks ...string) []byte {
	body := "WEBP"
	for i := 0; i < len(chunks); i += 2 {
		body += chunks[i] + string(binary.LittleEndian.AppendUint32(nil, uint32(len(chunks[i+1])))) + chunks[i+1]
		if len(chunks[i+1])%2 == 1 {
			body += "\x00"
		}
	}
	return []byte("RIFF" + string(binary.LittleEndian.AppendUint32(nil, uint32(len(body)))) + body)
}

func TestCleanKeepsOnlyThePicture(t *testing.T) {
	for _, format := range []string{"jpeg", "png"} {
		in := withSecrets(t, format)
		out, kind := clean(in)
		if kind != "image/"+format || bytes.Contains(out, []byte(secret)) {
			t.Errorf("%s: %q, hidden details kept: %v", format, kind, bytes.Contains(out, []byte(secret)))
			continue
		}
		before, _, err := image.Decode(bytes.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		after, _, err := image.Decode(bytes.NewReader(out))
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Errorf("%s: the picture changed: %v", format, err)
		}
		// Damaged files are refused, and never read past their end.
		for n := range len(out) {
			if got, _ := clean(out[:n]); got != nil {
				t.Fatalf("%s: %d of %d bytes were accepted", format, n, len(out))
			}
		}
	}

	out, kind := clean(webp("VP8X", "\x0c\x00\x00\x00\x01\x00\x00\x01\x00\x00", "VP8L", "abc", "EXIF", secret, "XMP ", secret))
	if want := webp("VP8X", "\x00\x00\x00\x00\x01\x00\x00\x01\x00\x00", "VP8L", "abc"); kind != "image/webp" || !bytes.Equal(out, want) {
		t.Errorf("webp %q: %q", kind, out)
	}
	for name, b := range map[string]string{"empty": "", "html": "<html>", "svg": "<svg/>", "gif": "GIF89a", "no picture": string(webp("EXIF", secret)),
		"huge chunk": "RIFF\x00\x00\x00\x00WEBPVP8 \xff\xff\xff\xff", "huge png chunk": pngStart + "\xff\xff\xff\xffIHDR1234"} {
		if out, kind := clean([]byte(b)); out != nil || kind != "" {
			t.Errorf("%s was accepted as %q", name, kind)
		}
	}
}
