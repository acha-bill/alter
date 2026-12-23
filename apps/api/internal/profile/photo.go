package profile

import (
	"context"
	"net/http"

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

// discard removes a file nothing points to any more. If storage is down the file
// stays private and unreachable, and goes when the account does.
func (s *Service) discard(ctx context.Context, owner uuid.UUID, key string) {
	if err := s.Files.Delete(ctx, key); err != nil {
		s.Log.WarnContext(ctx, "an old photo could not be deleted", "profile", owner)
	}
}
