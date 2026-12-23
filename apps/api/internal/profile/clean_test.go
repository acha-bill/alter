package profile_test

import (
	"context"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"alter/internal/platform/storage"
	"alter/internal/platform/testkit"
	"alter/internal/profile"
)

type cleanNow struct{}

func (cleanNow) Kind() string { return "profile.clean_files" }

func TestUnusedFilesGoAfterADay(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	var mu sync.Mutex
	files := map[string]time.Time{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodDelete {
			delete(files, strings.TrimPrefix(r.URL.Path, "/alter/"))
			w.WriteHeader(204)
			return
		}
		type object struct {
			Key          string
			LastModified time.Time
		}
		var out struct {
			XMLName  xml.Name `xml:"ListBucketResult"`
			Contents []object
		}
		for k, at := range files {
			if strings.HasPrefix(k, r.URL.Query().Get("prefix")) {
				out.Contents = append(out.Contents, object{k, at})
			}
		}
		w.Header().Set("Content-Type", "application/xml")
		xml.NewEncoder(w).Encode(out)
	}))
	defer server.Close()
	s3 := e.Deps.Config.S3
	s3.Endpoint, s3.PublicURL = server.URL, server.URL
	var err error
	if e.Deps.Files, err = storage.New(s3); err != nil {
		t.Fatal(err)
	}
	e.Use(profile.New(e.Deps))
	maya, noah := e.Member(t, "Maya"), e.Member(t, "Noah")
	key := func(id uuid.UUID, name string) string { return "members/" + id.String() + "/photo/" + name }
	e.Exec(t, `UPDATE profiles SET photo_key = $2 WHERE id = $1`, maya.ID, key(maya.ID, "used.jpg"))

	now := e.Clock.Now()
	week, hour := now.AddDate(0, 0, -7), now.Add(-time.Hour)
	run := func() []string {
		if _, err := e.Deps.Jobs.Insert(context.Background(), cleanNow{}, nil); err != nil {
			t.Fatal(err)
		}
		return e.TryJobs(t)
	}
	files[key(maya.ID, "used.jpg")] = week
	files[key(maya.ID, "old.jpg")] = week
	files[key(maya.ID, "new.jpg")] = hour
	files[key(noah.ID, "never-saved.jpg")] = week
	files[key(noah.ID, "just-now.jpg")] = hour
	files[key(uuid.New(), "left-behind.jpg")] = week
	files["other/file.txt"] = week
	files["members/readme.txt"] = week
	if f := run(); len(f) > 0 {
		t.Fatal(f)
	}
	for k, want := range map[string]bool{key(maya.ID, "used.jpg"): true, key(maya.ID, "new.jpg"): true, key(noah.ID, "just-now.jpg"): true,
		"other/file.txt": true, "members/readme.txt": true, key(maya.ID, "old.jpg"): false, key(noah.ID, "never-saved.jpg"): false} {
		if _, ok := files[k]; ok != want {
			t.Errorf("%s: kept %v", k, ok)
		}
	}
	if len(files) != 5 {
		t.Error(files)
	}

	// Another service's bucket: nothing is touched.
	for range 30 {
		files[key(uuid.New(), "theirs.jpg")] = week
	}
	if f := run(); len(f) != 1 || !strings.Contains(f[0], "Nothing was deleted") || len(files) != 35 {
		t.Fatal(f, len(files))
	}
}
