package profile

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/auth"
	"alter/internal/platform/httpx"
	"alter/internal/platform/storage"
)

func (s *Service) newPhoto(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		ContentType string `json:"content_type"`
		Size        int64  `json:"size"`
	}](r)
	if err != nil {
		return nil, err
	}
	up, err := s.Files.NewUpload(ctx, auth.Profile(ctx).ID, storage.Photo, in.ContentType, in.Size)
	if err != nil {
		return nil, err
	}
	return up, nil
}

func (s *Service) confirmPhoto(ctx context.Context, r *http.Request) (any, error) {
	in, err := httpx.Decode[struct {
		Key string `json:"key"`
	}](r)
	if err != nil {
		return nil, err
	}
	me := auth.Profile(ctx).ID
	kept, err := s.Files.Confirm(ctx, me, storage.Photo, in.Key)
	if err != nil {
		return nil, err
	}
	old, out, err := s.swapPhoto(ctx, &kept)
	if err != nil {
		s.discard(ctx, me, kept)
		return nil, err
	}
	s.discard(ctx, me, in.Key)
	if old != nil && *old != in.Key {
		s.discard(ctx, me, *old)
	}
	return out, nil
}

func (s *Service) deletePhoto(ctx context.Context, _ *http.Request) (any, error) {
	old, _, err := s.swapPhoto(ctx, nil)
	if err == nil && old != nil {
		s.discard(ctx, auth.Profile(ctx).ID, *old)
	}
	return nil, err
}

func (s *Service) swapPhoto(ctx context.Context, key *string) (old *string, out any, err error) {
	out, err = s.change(ctx, func(tx pgx.Tx, me Me) error {
		if err := tx.QueryRow(ctx, `SELECT photo_key FROM profiles WHERE id = $1`, me.ID).Scan(&old); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE profiles SET photo_key = $2, updated_at = $3 WHERE id = $1`, me.ID, key, s.Clock())
		return err
	})
	return old, out, err
}

const uploadKept = 24 * time.Hour

type cleanFilesArgs struct{}

func (cleanFilesArgs) Kind() string { return "profile.clean_files" }

// cleanFiles removes uploads that were never confirmed and photos whose deletion
// failed. A key is chosen anew each time a photo is saved, so a file that is old and
// unused can never come into use.
func (s *Service) cleanFiles(ctx context.Context) error {
	n, err := s.Files.Unused(ctx, s.Clock().Add(-uploadKept), func(keys []string) ([]string, error) {
		rows, err := s.DB.Query(ctx, `SELECT id, COALESCE(photo_key, '') FROM profiles`)
		if err != nil {
			return nil, err
		}
		photos := map[uuid.UUID]string{}
		var id uuid.UUID
		var photo string
		if _, err := pgx.ForEachRow(rows, []any{&id, &photo}, func() error { photos[id] = photo; return nil }); err != nil {
			return nil, err
		}
		var unused []string
		known, strangers := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
		for _, key := range keys {
			owner, ok := storage.Owner(key)
			if !ok {
				continue // not a member's file
			}
			used, exists := photos[owner]
			if exists {
				known[owner] = true
			} else {
				strangers[owner] = true
			}
			if key != used {
				unused = append(unused, key)
			}
		}
		// Erasing an account removes its files, so files of unknown members are rare.
		// Many of them mean that the settings join the wrong database and bucket.
		if len(strangers) > 20 && len(strangers) > len(known) {
			return nil, errors.New("most stored files belong to nobody in this database: check DATABASE_URL and S3_BUCKET. Nothing was deleted")
		}
		return unused, nil
	})
	if n > 0 {
		s.Log.InfoContext(ctx, "unused files deleted", "files", n)
	}
	return err
}

// discard removes a file nothing points to any more. If storage is down the file
// stays private and unreachable, and goes with the daily cleaning.
func (s *Service) discard(ctx context.Context, owner uuid.UUID, key string) {
	if err := s.Files.Delete(ctx, key); err != nil {
		s.Log.WarnContext(ctx, "an old photo could not be deleted", "profile", owner)
	}
}
