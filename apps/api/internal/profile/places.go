package profile

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"alter/internal/platform/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// GeoNames data, CC BY 4.0. See scripts/build-places.py. The same catalogue
// drives local suggestions and the server-side allowlist. No device point is sent.
//
//go:embed places.json.gz
var directory []byte

var places = func() map[string][]float64 {
	r, err := gzip.NewReader(bytes.NewReader(directory))
	if err != nil {
		panic(err)
	}
	defer r.Close()
	var rows map[string][]float64
	if err := json.NewDecoder(r).Decode(&rows); err != nil {
		panic(err)
	}
	return rows
}()

func placeDirectory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(directory)
		return
	}
	reader, err := gzip.NewReader(bytes.NewReader(directory))
	if err != nil {
		http.Error(w, "Places unavailable", 500)
		return
	}
	defer reader.Close()
	_, _ = io.Copy(w, reader)
}

// UpgradePlaces converts pre-directory profile places once. Keep a recognized
// place or city suffix, never guess from a device position. Unrecognized places
// need a fresh choice. Never broaden a name into a more specific public label.
func UpgradePlaces(ctx context.Context, pool *pgxpool.Pool) error {
	return db.Tx(ctx, pool, func(tx pgx.Tx) error {
		wide := []string{}
		for label, point := range places {
			if len(point) == 0 {
				wide = append(wide, label)
			}
		}
		// Provinces and countries saved before they could be searched.
		if _, err := tx.Exec(ctx, `UPDATE profiles SET wide_area = location IS NULL AND area_label = ANY($1)
			WHERE wide_area IS NULL AND NOT legacy_place`, wide); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT DISTINCT area_label FROM profiles WHERE legacy_place`)
		if err != nil {
			return err
		}
		labels, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(labels) == 0 {
			return err
		}
		cities := map[string]bool{}
		for label, point := range places {
			if len(point) == 2 {
				city, _, _ := strings.Cut(label, ", ")
				cities[city] = true
			}
		}
		for _, old := range labels {
			label := old
			var lat, lng any
			point, known := places[label]
			if known {
				if len(point) == 2 {
					lat, lng = point[0], point[1]
				}
			} else {
				// A city name alone can refer to several different places. Keep only
				// the text until the member chooses the precise city from the directory.
				for !cities[label] && label != "" {
					_, label, _ = strings.Cut(label, ", ")
				}
			}
			if _, err := tx.Exec(ctx, `
     WITH changed AS (
       UPDATE profiles SET legacy_place=false,area_label=$2,wide_area=$5,
         area_visibility=CASE WHEN $1<>$2 THEN 'private'::visibility ELSE area_visibility END,location=ST_SetSRID(ST_MakePoint($3,$4),4326)::geography
       WHERE legacy_place AND area_label=$1 RETURNING id
     )
     UPDATE memories SET body=CASE WHEN $2='' THEN 'No place selected' ELSE 'Lives around '||$2 END,
       visibility='private',updated_at=now()
     WHERE profile_id IN (SELECT id FROM changed) AND key='identity.area' AND $1<>$2`, old, label, lng, lat, known && len(point) == 0); err != nil {
				return err
			}
		}
		return nil
	})
}
