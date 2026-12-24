package admin

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/platform/db"
)

type settings struct {
	Enabled   bool   `json:"enabled"`
	Maximum   int    `json:"maximum"`
	Automatic bool   `json:"automatic"`
	Activity  string `json:"activity"`
	IdleMin   int    `json:"idle_min"`
	IdleMax   int    `json:"idle_max"`
	MoveMin   int    `json:"move_min"`
	MoveMax   int    `json:"move_max"`
	Schedule  bool   `json:"schedule"`
}
type resident struct {
	Name      string            `json:"name"`
	Avatar    string            `json:"avatar_id"`
	Accent    string            `json:"accent"`
	Accessory string            `json:"accessory"`
	Active    bool              `json:"active"`
	Districts []string          `json:"districts"`
	Pace      string            `json:"pace"`
	Idle      int               `json:"idle"`
	Move      int               `json:"move"`
	Schedule  map[string]string `json:"schedule"`
}

func (v settings) valid() bool {
	return v.Maximum >= 0 && v.Maximum <= 50 && slices.Contains([]string{"low", "normal", "high"}, v.Activity) &&
		v.IdleMin >= 5 && v.IdleMax >= v.IdleMin && v.IdleMax <= 1800 &&
		v.MoveMin >= 15 && v.MoveMax >= v.MoveMin && v.MoveMax <= 3600
}
func (s *server) validDistrict(id string) bool {
	d, ok := s.cat.District(id)
	return ok && !d.OwnerOnly && id != "home" && id != "worship"
}
func (s *server) validResident(v resident) bool {
	if v.Name == "" || strings.IndexFunc(v.Name, unicode.IsControl) >= 0 || utf8.RuneCountInString(v.Name) > 24 ||
		s.cat.CheckLook(v.Avatar, v.Accent, v.Accessory) != nil || len(v.Districts) < 1 || len(v.Districts) > 12 ||
		!slices.Contains([]string{"relaxed", "normal", "brisk"}, v.Pace) ||
		(v.Idle != 0 && (v.Idle < 5 || v.Idle > 1800)) || (v.Move != 0 && (v.Move < 15 || v.Move > 3600)) {
		return false
	}
	for i, id := range v.Districts {
		if !s.validDistrict(id) || slices.Contains(v.Districts[:i], id) {
			return false
		}
	}
	if len(v.Schedule) != 4 {
		return false
	}
	for _, period := range []string{"morning", "afternoon", "evening", "night"} {
		id, ok := v.Schedule[period]
		if !ok || id != "" && !s.validDistrict(id) {
			return false
		}
	}
	return true
}
func (s *server) world(w http.ResponseWriter, r *http.Request) {
	var revision int64
	var cfg settings
	var list []object
	err := s.pool.QueryRow(r.Context(), `SELECT revision,config, (SELECT coalesce(jsonb_agg(config || jsonb_build_object('id',id) ORDER BY lower(config->>'name'),id),'[]') FROM admin_residents) FROM admin_world`).Scan(&revision, &cfg, &list)
	if err != nil {
		failure(w, err)
		return
	}
	avatars, accents, accessories := []string{}, []string{"default"}, []string{"none"}
	for _, a := range s.cat.Avatars() {
		avatars = append(avatars, a.ID)
		for _, p := range a.Palettes {
			accents = append(accents, p.ID)
		}
		for _, p := range a.Accessories {
			accessories = append(accessories, p.ID)
		}
	}
	districts := []object{}
	for _, d := range s.cat.Districts() {
		if s.validDistrict(d.ID) {
			districts = append(districts, object{"id": d.ID, "name": d.Name})
		}
	}
	respond(w, 200, object{"revision": revision, "settings": cfg, "residents": list, "options": object{"districts": districts, "avatars": avatars, "accents": accents, "accessories": accessories}})
}

var full = errors.New("maximum residents")

func (s *server) changeWorld(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Revision int64     `json:"revision"`
		Settings *settings `json:"settings"`
		Resident *resident `json:"resident"`
	}
	if !decode(r, &body) || body.Revision < 1 {
		problem(w, 400, "Invalid change. Refresh and try again.")
		return
	}
	global := r.URL.Path == "/admin-api/world"
	if global {
		if body.Settings == nil || !body.Settings.valid() || body.Resident != nil {
			problem(w, 422, "Check the population and time ranges.")
			return
		}
	} else if r.Method != http.MethodDelete {
		if body.Resident != nil {
			body.Resident.Name = strings.TrimSpace(body.Resident.Name)
		}
		if body.Resident == nil || !s.validResident(*body.Resident) || body.Settings != nil {
			problem(w, 422, "Check the name, look, destinations and schedule.")
			return
		}
	}
	var id uuid.UUID
	if r.PathValue("id") != "" {
		var err error
		id, err = uuid.Parse(r.PathValue("id"))
		if err != nil {
			problem(w, 400, "Invalid resident.")
			return
		}
	}
	err := db.Tx(r.Context(), s.pool, func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := lockOperator(ctx, tx, Actor(r)); err != nil {
			return err
		}
		var old settings
		if err := tx.QueryRow(ctx, `SELECT config FROM admin_world WHERE revision=$1 FOR UPDATE`, body.Revision).Scan(&old); err != nil {
			return err
		}
		rev := body.Revision + 1
		cfg := old
		if global {
			cfg = *body.Settings
		}
		if _, err := tx.Exec(ctx, `UPDATE admin_world SET revision=$1,config=$2`, rev, cfg); err != nil {
			return err
		}
		if global {
			return Audit(ctx, tx, Actor(r), "world.update", "world", object{"before": old, "after": cfg, "revision": rev})
		}
		return mutateResident(ctx, tx, Actor(r), id, r.Method, body.Resident, rev)
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		problem(w, 409, "World settings have changed. Refresh before editing.")
	case errors.Is(err, full):
		problem(w, 409, "Remove a resident before adding another. The limit is 50.")
	case err != nil:
		failure(w, err)
	default:
		s.world(w, r)
	}
}
func mutateResident(ctx context.Context, tx pgx.Tx, actor, id uuid.UUID, method string, next *resident, rev int64) error {
	details := object{"revision": rev}
	action := "resident.create"
	if method == http.MethodPost {
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM admin_residents").Scan(&count); err != nil {
			return err
		}
		if count >= 50 {
			return full
		}
		if err := tx.QueryRow(ctx, "INSERT INTO admin_residents(config) VALUES ($1) RETURNING id", next).Scan(&id); err != nil {
			return err
		}
	} else {
		var before resident
		if err := tx.QueryRow(ctx, "SELECT config FROM admin_residents WHERE id=$1 FOR UPDATE", id).Scan(&before); err != nil {
			return err
		}
		details["before"] = before
		if method == http.MethodDelete {
			action = "resident.delete"
			if _, err := tx.Exec(ctx, "DELETE FROM admin_residents WHERE id=$1", id); err != nil {
				return err
			}
		} else {
			action = "resident.update"
			if _, err := tx.Exec(ctx, "UPDATE admin_residents SET config=$2, updated_at=now() WHERE id=$1", id, next); err != nil {
				return err
			}
		}
	}
	if method != http.MethodDelete {
		details["after"] = next
	}
	return Audit(ctx, tx, actor, action, id.String(), details)
}
