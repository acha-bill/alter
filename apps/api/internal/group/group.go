// Package group owns small groups: forming them, invitations and membership.
//
// Nobody learns who declined, and two people who blocked each other are never
// placed together or told why.
package group

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"alter/internal/analytics"
	"alter/internal/catalog"
	"alter/internal/chat"
	"alter/internal/notify"
	"alter/internal/platform"
	"alter/internal/platform/auth"
	"alter/internal/platform/db"
	"alter/internal/platform/httpx"
	"alter/internal/platform/realtime"
	"alter/internal/profile"
	"alter/internal/world"
)

const (
	minActive = 3  // people needed before a group chat opens
	maxInvite = 11 // people in one request
	maxAsked  = 40 // people ever asked to join one group
	// Invitations lapse, answered or not, so that a decline never shows.
	inviteFor = 14 * 24 * time.Hour
)

type Service struct {
	platform.Deps
	catalog *catalog.Catalog
	people  chat.People
	chat    *chat.Service
	notices *notify.Service
	events  chat.Tracker
}

func New(d platform.Deps, c *catalog.Catalog, people chat.People, chats *chat.Service, notices *notify.Service, events chat.Tracker) *Service {
	return &Service{d, c, people, chats, notices, events}
}

func (s *Service) Routes(r httpx.Router) {
	r.Handle("GET /v1/groups", httpx.Handle(s.list))
	r.Handle("POST /v1/groups", httpx.Limit(httpx.Rate{Count: 10, Per: time.Hour}, httpx.Handle(s.create)))
	r.Handle("GET /v1/groups/{id}", httpx.Handle(s.get))
	r.Handle("POST /v1/groups/{id}/invitations", httpx.Limit(httpx.Rate{Count: 30, Per: time.Hour}, httpx.Handle(s.invite)))
	r.Handle("POST /v1/groups/{id}/{action}", httpx.Handle(s.act))
}

// Group is the contract's Group. Members leaves out the caller.
type Group struct {
	ID             uuid.UUID        `json:"id"`
	Name           string           `json:"name"`
	Purpose        string           `json:"purpose"`
	Category       string           `json:"category"`
	Cadence        string           `json:"cadence"`
	TargetSize     int              `json:"target_size"`
	State          string           `json:"state"`
	MyState        string           `json:"my_state"`
	IsOwner        bool             `json:"is_owner"`
	Reason         string           `json:"reason"`
	JoinedCount    int              `json:"joined_count"`
	PendingCount   int              `json:"pending_count"` // invitations sent lately that led to no join; a decline does not change it
	Members        []profile.Person `json:"members"`
	ConversationID *uuid.UUID       `json:"conversation_id"`

	joined []uuid.UUID
}

var notFound = httpx.NotFound("We could not find that group.")

// load returns groups the caller is in or invited to, or only the one named.
func (s *Service) load(ctx context.Context, q db.Querier, me uuid.UUID, only *uuid.UUID) ([]Group, error) {
	rows, err := q.Query(ctx, `
		SELECT g.id, g.name, g.purpose, g.category, g.cadence, g.target_size, g.state, m.state, g.owner_id = m.profile_id, m.reason,
		  ARRAY(SELECT x.profile_id FROM group_members x JOIN profiles p ON p.id = x.profile_id
			WHERE x.group_id = g.id AND x.state = 'joined' AND p.suspended_at IS NULL AND p.deleted_at IS NULL
			ORDER BY x.decided_at, x.profile_id),
		  (SELECT count(*) FROM group_members x WHERE x.group_id = g.id AND x.state IN ('invited', 'declined') AND x.invited_at > $3)::int,
		  CASE WHEN m.state = 'joined' THEN c.id END
		FROM group_members m JOIN groups g ON g.id = m.group_id LEFT JOIN conversations c ON c.group_id = g.id
		WHERE m.profile_id = $1 AND ($2::uuid IS NULL OR g.id = $2)
		  AND (m.state = 'joined' OR (m.state = 'invited' AND g.state <> 'closed' AND m.invited_at > $3))
		ORDER BY m.state, g.created_at DESC, g.id LIMIT 200`, me, only, s.Clock().Add(-inviteFor))
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Group, error) {
		var g Group
		err := row.Scan(&g.ID, &g.Name, &g.Purpose, &g.Category, &g.Cadence, &g.TargetSize, &g.State, &g.MyState, &g.IsOwner,
			&g.Reason, &g.joined, &g.PendingCount, &g.ConversationID)
		g.JoinedCount = len(g.joined)
		return g, err
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Members = []profile.Person{}
		for _, id := range out[i].joined {
			if id == me {
				continue
			}
			p, err := s.people.Person(ctx, q, me, id)
			if errors.Is(err, profile.ErrNoPerson) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out[i].Members = append(out[i].Members, p)
		}
	}
	return out, nil
}

func (s *Service) one(ctx context.Context, q db.Querier, me, id uuid.UUID) (Group, error) {
	list, err := s.load(ctx, q, me, &id)
	if err == nil && len(list) == 0 {
		err = notFound
	}
	if err != nil {
		return Group{}, err
	}
	return list[0], nil
}

func (s *Service) list(ctx context.Context, _ *http.Request) (any, error) {
	items, err := s.load(ctx, s.DB, auth.Profile(ctx).ID, nil)
	return map[string]any{"items": items}, err
}

func (s *Service) get(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.one(ctx, s.DB, auth.Profile(ctx).ID, id)
}

func (s *Service) create(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx)
	in, err := httpx.Decode[struct {
		Name                string      `json:"name"`
		Purpose             string      `json:"purpose"`
		Category            string      `json:"category"`
		Cadence             string      `json:"cadence"`
		TargetSize          int         `json:"target_size"`
		IntentionID         *uuid.UUID  `json:"intention_id"`
		InviteConnectionIDs []uuid.UUID `json:"invite_connection_ids"`
	}](r)
	if err != nil {
		return nil, err
	}
	in.Name, in.Purpose = strings.Join(strings.Fields(in.Name), " "), strings.TrimSpace(in.Purpose)
	if in.Cadence == "" {
		in.Cadence = "once"
	}
	category, known := s.catalog.Category(in.Category)
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > 60 || strings.ContainsRune(in.Name, 0):
		return nil, httpx.Invalid("Give the group a name of up to 60 characters.")
	case in.Purpose == "" || utf8.RuneCountInString(in.Purpose) > 300 || strings.ContainsRune(in.Purpose, 0):
		return nil, httpx.Invalid("Say what the group is for in up to 300 characters.")
	case profile.TooPrecise(in.Name) || profile.TooPrecise(in.Purpose):
		// Alter puts both in emails to the people invited.
		return nil, httpx.Invalid("Leave addresses, links and contact details out of the name and purpose. You can share them in the group chat.")
	case !known:
		return nil, httpx.Invalid("Choose one of the listed categories.")
	case category.Sensitive:
		return nil, httpx.Invalid("Groups are not available for this category. It works one to one only.")
	case in.Cadence != "once" && in.Cadence != "weekly" && in.Cadence != "fortnightly" && in.Cadence != "monthly":
		return nil, httpx.Invalid("Choose once, weekly, every two weeks or monthly.")
	case in.TargetSize < 3 || in.TargetSize > 12:
		return nil, httpx.Invalid("A group needs 3 to 12 people, including you.")
	}
	var out Group
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		people, err := s.invitees(ctx, tx, me.ID, in.InviteConnectionIDs)
		if err != nil {
			return err
		}
		if in.IntentionID != nil {
			var mine bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM intentions WHERE id = $1 AND profile_id = $2)`, in.IntentionID, me.ID).Scan(&mine); err != nil {
				return err
			}
			if !mine {
				return httpx.NotFound("We could not find that intention.")
			}
		}
		now := s.Clock()
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO groups (owner_id, intention_id, name, purpose, category, cadence, target_size, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			me.ID, in.IntentionID, in.Name, in.Purpose, in.Category, in.Cadence, in.TargetSize, now).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO group_members (group_id, profile_id, state, reason, invited_at, decided_at)
			VALUES ($1, $2, 'joined', 'You started this group.', $3, $3)`, id, me.ID, now); err != nil {
			return err
		}
		if err := world.Record(ctx, tx, me.ID, world.Event{Kind: world.GroupForming, District: category.DistrictID,
			Refs: world.Refs{Group: &id}, Text: "“" + in.Name + "” is forming.", Dedupe: "group/" + id.String() + "/forming"}); err != nil {
			return err
		}
		if err := s.inviteAll(ctx, tx, id, me, people); err != nil {
			return err
		}
		out, err = s.one(ctx, tx, me.ID, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return httpx.Created(out), nil
}

// invitees turns the caller's connection ids into people and locks their contact.
func (s *Service) invitees(ctx context.Context, tx pgx.Tx, me uuid.UUID, connections []uuid.UUID) ([]uuid.UUID, error) {
	if len(connections) > maxInvite {
		return nil, httpx.Invalid("Invite up to 11 people at a time.")
	}
	read := func() ([]uuid.UUID, error) {
		rows, err := tx.Query(ctx, `SELECT DISTINCT p.id FROM connections k
			JOIN profiles p ON p.id = CASE WHEN k.a_id = $1 THEN k.b_id ELSE k.a_id END
			WHERE k.id = ANY ($2) AND $1 IN (k.a_id, k.b_id) AND k.ended_at IS NULL
			  AND p.suspended_at IS NULL AND p.deleted_at IS NULL AND NOT is_blocked($1, p.id)`, me, connections)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	}
	people, err := read()
	if err != nil {
		return nil, err
	}
	if err := chat.LockContact(ctx, tx, append(people, me)...); err != nil {
		return nil, err
	}
	if people, err = read(); err != nil { // again, now that nothing can change
		return nil, err
	}
	distinct := map[uuid.UUID]bool{}
	for _, id := range connections {
		distinct[id] = true
	}
	if len(people) != len(distinct) {
		return nil, httpx.Invalid("You can invite only people you are connected to. Reload the list and choose again.")
	}
	return people, nil
}

func (s *Service) invite(ctx context.Context, r *http.Request) (any, error) {
	me := auth.Profile(ctx)
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	in, err := httpx.Decode[struct {
		ConnectionIDs []uuid.UUID `json:"connection_ids"`
	}](r)
	if err != nil {
		return nil, err
	}
	if len(in.ConnectionIDs) == 0 {
		return nil, httpx.Invalid("Choose at least one person to invite.")
	}
	var out Group
	err = db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		people, err := s.invitees(ctx, tx, me.ID, in.ConnectionIDs)
		if err != nil {
			return err
		}
		g, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if state := g.members[me.ID].state; state != "joined" {
			return notFound
		}
		switch {
		case g.owner != me.ID:
			return httpx.Conflict("not_group_owner", "Only the person who runs this group can invite people.")
		case g.state == "closed":
			return errClosed
		}
		if err := s.inviteAll(ctx, tx, id, me, people); err != nil {
			return err
		}
		out, err = s.one(ctx, tx, me.ID, id)
		return err
	})
	return out, err
}

var (
	errClosed = httpx.Conflict("group_closed", "This group is closed.")
	errFull   = httpx.Conflict("group_full", "This group is already full.")
	errGone   = httpx.Conflict("invitation_closed", "This invitation is no longer open.")
)

func (s *Service) inviteAll(ctx context.Context, tx pgx.Tx, id uuid.UUID, me auth.Caller, people []uuid.UUID) error {
	if len(people) == 0 {
		return nil
	}
	g, err := lock(ctx, tx, id)
	if err != nil {
		return err
	}
	for _, who := range people {
		// The answer is the same whether or not the invitation went out.
		if _, err := s.place(ctx, tx, g, who, me.FirstName+" invited you because you are connected.",
			me.FirstName+" invited you to “"+g.name+"”", me.ID); err != nil {
			return err
		}
	}
	return s.tell(ctx, tx, g)
}

// Propose invites someone the owner's agent found, who need not be connected to
// the owner. The caller has already checked that they fit, and that both sides may
// be told of each other. reason is shown to the candidate, so it must be neutral
// and hold nothing undisclosed. The result says whether an invitation went out.
// Never show it to a member: false can mean a decline or a block.
func (s *Service) Propose(ctx context.Context, tx pgx.Tx, group, candidate uuid.UUID, reason string) (bool, error) {
	if err := chat.LockContact(ctx, tx, candidate); err != nil {
		return false, err
	}
	g, err := lock(ctx, tx, group)
	if err != nil {
		return false, err
	}
	if g.state == "closed" || g.count("joined") >= g.target {
		return false, nil
	}
	placed, err := s.place(ctx, tx, g, candidate, reason, "“"+g.name+"” has a place for you", g.owner)
	if err != nil || !placed {
		return false, err
	}
	return true, s.tell(ctx, tx, g)
}

// place records one invitation. The caller holds the contact lock of who and then
// the group. Someone who may not meet a member is recorded as having declined, so
// that the group looks the same from outside.
func (s *Service) place(ctx context.Context, tx pgx.Tx, g *held, who uuid.UUID, reason, title string, from uuid.UUID) (bool, error) {
	now := s.Clock()
	old, known := g.members[who]
	switch {
	case old.state == "joined", old.state == "invited" && old.invited.After(now.Add(-inviteFor)):
		return false, nil
	case !known && len(g.members) >= maxAsked:
		return false, httpx.Conflict("too_many_invitations", "This group has sent as many invitations as it can. Start another group to invite more people.")
	}
	var allowed bool
	if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM group_members m WHERE m.group_id = $1 AND m.state = 'joined' AND is_blocked(m.profile_id, $2))
		AND EXISTS (SELECT 1 FROM profiles WHERE id = $2 AND suspended_at IS NULL AND deleted_at IS NULL)`, g.id, who).Scan(&allowed); err != nil {
		return false, err
	}
	state := "invited"
	if !allowed || old.state == "declined" { // a no is final, and stays private
		state = "declined"
	}
	if _, err := tx.Exec(ctx, `INSERT INTO group_members (group_id, profile_id, state, reason, invited_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (group_id, profile_id) DO UPDATE SET state = EXCLUDED.state, reason = EXCLUDED.reason,
			invited_at = EXCLUDED.invited_at, decided_at = CASE WHEN group_members.state = 'declined' THEN group_members.decided_at END`, g.id, who, state, reason, now); err != nil {
		return false, err
	}
	g.members[who] = member{state, now, nil}
	if state != "invited" {
		return false, nil
	}
	return true, s.notices.Send(ctx, tx, who, notify.Notice{Kind: notify.Group, Title: title, Body: g.purpose,
		Link: "/groups/" + g.id.String(), DedupeKey: g.key("invite/" + from.String() + "/" + now.Format(time.RFC3339))})
}

type member struct {
	state   string
	invited time.Time
	decided *time.Time
}

// held is a group whose row is locked until the transaction ends.
type held struct {
	id, owner            uuid.UUID
	name, purpose, state string
	target               int
	members              map[uuid.UUID]member
}

func (g *held) key(event string) string { return "group/" + g.id.String() + "/" + event }

func (g *held) count(state string) (n int) {
	for _, m := range g.members {
		if m.state == state {
			n++
		}
	}
	return n
}

func lock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*held, error) {
	g := &held{id: id, members: map[uuid.UUID]member{}}
	err := tx.QueryRow(ctx, `SELECT owner_id, name, purpose, state, target_size FROM groups WHERE id = $1 FOR UPDATE`, id).
		Scan(&g.owner, &g.name, &g.purpose, &g.state, &g.target)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT profile_id, state, invited_at, decided_at FROM group_members WHERE group_id = $1`, id)
	if err != nil {
		return nil, err
	}
	var who uuid.UUID
	var m member
	_, err = pgx.ForEachRow(rows, []any{&who, &m.state, &m.invited, &m.decided}, func() error { g.members[who] = m; return nil })
	return g, err
}

// tell refreshes the group for everyone who can see it.
func (s *Service) tell(ctx context.Context, tx pgx.Tx, g *held) error {
	for who, m := range g.members {
		if m.state == "joined" || m.state == "invited" {
			if err := s.Realtime.Publish(ctx, tx, who, realtime.GroupUpdated, realtime.Payload{"id": g.id}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) act(ctx context.Context, r *http.Request) (any, error) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.Act(ctx, auth.Profile(ctx).ID, id, r.PathValue("action"))
}

// Act joins, declines, leaves or closes a group for one member. Repeating an
// action succeeds.
func (s *Service) Act(ctx context.Context, me, id uuid.UUID, action string) (Group, error) {
	var out Group
	var refused error // reported after the transaction commits
	err := db.Tx(ctx, s.DB, func(tx pgx.Tx) error {
		if err := chat.LockContact(ctx, tx, me); err != nil {
			return err
		}
		g, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		mine, known := g.members[me]
		if !known {
			return notFound
		}
		switch action {
		case "join":
			refused, err = s.join(ctx, tx, g, me, mine)
		case "decline":
			err = s.decline(ctx, tx, g, me, mine)
		case "leave":
			if mine.state == "left" {
				break
			}
			if mine.state != "joined" {
				return notFound
			}
			err = s.out(ctx, tx, g, me, "left")
		case "close":
			if mine.state != "joined" {
				return notFound
			}
			err = s.close(ctx, tx, g, me)
		default:
			return httpx.NotFound("There is nothing at this address.")
		}
		if err != nil || refused != nil {
			return err
		}
		if g.members[me].state == "joined" {
			out, err = s.one(ctx, tx, me, id)
			return err
		}
		// Nothing but the outcome, now that the group is no longer theirs to see.
		out = Group{ID: id, Name: g.name, Purpose: g.purpose, State: g.state, MyState: g.members[me].state, TargetSize: g.target, Members: []profile.Person{}}
		return tx.QueryRow(ctx, `SELECT category, cadence FROM groups WHERE id = $1`, id).Scan(&out.Category, &out.Cadence)
	})
	if err == nil {
		err = refused
	}
	return out, err
}

func (s *Service) join(ctx context.Context, tx pgx.Tx, g *held, me uuid.UUID, mine member) (refused, err error) {
	now := s.Clock()
	switch {
	case mine.state == "joined":
		return nil, nil
	case mine.state != "invited":
		return notFound, nil
	case g.state == "closed", !mine.invited.After(now.Add(-inviteFor)):
		return errGone, nil
	case g.count("joined") >= g.target:
		return errFull, nil
	}
	rows, err := tx.Query(ctx, `SELECT profile_id, state FROM group_members WHERE group_id = $1 AND state IN ('invited', 'joined')
		AND profile_id <> $2 AND is_blocked(profile_id, $2)`, g.id, me)
	if err != nil {
		return nil, err
	}
	type apart struct {
		ID    uuid.UUID
		State string
	}
	blocked, err := pgx.CollectRows(rows, pgx.RowToStructByPos[apart])
	if err != nil {
		return nil, err
	}
	for _, b := range blocked {
		if b.State == "joined" {
			return errGone, s.drop(ctx, tx, g, me)
		}
	}
	for _, b := range blocked { // they can no longer be placed together
		if err := s.drop(ctx, tx, g, b.ID); err != nil {
			return nil, err
		}
	}
	if err := s.set(ctx, tx, g, me, "joined"); err != nil {
		return nil, err
	}
	if err := s.events.Track(ctx, tx, me, analytics.GroupJoined, nil); err != nil {
		return nil, err
	}
	var conversation *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT (SELECT id FROM conversations WHERE group_id = $1)`, g.id).Scan(&conversation); err != nil {
		return nil, err
	}
	if conversation != nil {
		if err := s.chat.Join(ctx, tx, *conversation, me); err != nil {
			return nil, err
		}
	}
	if joined := g.count("joined"); joined >= minActive && g.state == "forming" {
		if err := s.activate(ctx, tx, g, conversation, joined); err != nil {
			return nil, err
		}
	} else if g.owner != me {
		var name string
		if err := tx.QueryRow(ctx, `SELECT first_name FROM profiles WHERE id = $1`, me).Scan(&name); err != nil {
			return nil, err
		}
		if err := s.notices.Send(ctx, tx, g.owner, notify.Notice{Kind: notify.Group, Title: name + " joined “" + g.name + "”",
			Link: "/groups/" + g.id.String(), DedupeKey: g.key("joined/" + me.String())}); err != nil {
			return nil, err
		}
	}
	return nil, s.tell(ctx, tx, g)
}

// activate opens the group chat the first time enough people have joined.
func (s *Service) activate(ctx context.Context, tx pgx.Tx, g *held, conversation *uuid.UUID, joined int) error {
	g.state = "active"
	if _, err := tx.Exec(ctx, `UPDATE groups SET state = 'active' WHERE id = $1`, g.id); err != nil {
		return err
	}
	if conversation != nil {
		return nil // it was active before
	}
	id, err := s.chat.OpenGroup(ctx, tx, g.id, g.purpose)
	if err != nil {
		return err
	}
	for who, m := range g.members {
		if m.state != "joined" {
			continue
		}
		if err := s.chat.Join(ctx, tx, id, who); err != nil {
			return err
		}
		if err := s.notices.Send(ctx, tx, who, notify.Notice{Kind: notify.Group, Title: "“" + g.name + "” is ready",
			Body: "Enough people joined, so the group chat is open.", Link: "/chats/" + id.String(), DedupeKey: g.key("ready")}); err != nil {
			return err
		}
	}
	return s.events.Track(ctx, tx, g.owner, analytics.GroupFormed, map[string]any{"size": joined})
}

func (s *Service) decline(ctx context.Context, tx pgx.Tx, g *held, me uuid.UUID, mine member) error {
	switch mine.state {
	case "declined":
		return nil
	case "invited":
	case "joined":
		return httpx.Conflict("already_joined", "You are already in this group. Leave it instead.")
	default:
		return notFound
	}
	if err := s.set(ctx, tx, g, me, "declined"); err != nil {
		return err
	}
	// Only their own screens change. An event to the others would give it away.
	return s.Realtime.Publish(ctx, tx, me, realtime.GroupUpdated, realtime.Payload{"id": g.id})
}

// drop ends an invitation because of a block. Without a date it is not the
// member's own decision, and their data export leaves it out.
func (s *Service) drop(ctx context.Context, tx pgx.Tx, g *held, who uuid.UUID) error {
	if err := s.set(ctx, tx, g, who, "declined"); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE group_members SET decided_at = NULL WHERE group_id = $1 AND profile_id = $2`, g.id, who)
	return err
}

func (s *Service) set(ctx context.Context, tx pgx.Tx, g *held, who uuid.UUID, state string) error {
	now := s.Clock()
	if _, err := tx.Exec(ctx, `UPDATE group_members SET state = $3, decided_at = $4 WHERE group_id = $1 AND profile_id = $2`, g.id, who, state, now); err != nil {
		return err
	}
	m := g.members[who]
	m.state, m.decided = state, &now
	g.members[who] = m
	return nil
}

// out ends someone's membership and their access to the chat in one step.
func (s *Service) out(ctx context.Context, tx pgx.Tx, g *held, who uuid.UUID, state string) error {
	if err := s.set(ctx, tx, g, who, state); err != nil {
		return err
	}
	var conversation *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT (SELECT id FROM conversations WHERE group_id = $1)`, g.id).Scan(&conversation); err != nil {
		return err
	}
	if conversation != nil {
		if err := s.chat.Leave(ctx, tx, *conversation, who); err != nil {
			return err
		}
	}
	joined := g.count("joined")
	if g.owner == who && joined > 0 {
		if err := tx.QueryRow(ctx, `UPDATE groups SET owner_id = (SELECT m.profile_id FROM group_members m JOIN profiles p ON p.id = m.profile_id
			WHERE m.group_id = $1 AND m.state = 'joined' ORDER BY p.suspended_at IS NOT NULL OR p.deleted_at IS NOT NULL, m.decided_at, m.profile_id LIMIT 1)
			WHERE id = $1 RETURNING owner_id`, g.id).Scan(&g.owner); err != nil {
			return err
		}
		if err := s.notices.Send(ctx, tx, g.owner, notify.Notice{Kind: notify.Group, Title: "You now run “" + g.name + "”",
			Body: "The person who started it left. You can invite people or close the group.",
			Link: "/groups/" + g.id.String(), DedupeKey: g.key("owner/" + g.owner.String())}); err != nil {
			return err
		}
	}
	switch {
	case joined == 0:
		g.state = "closed"
	case joined < minActive && g.state == "active":
		g.state = "forming" // the chat stays open while others can still join
	}
	if _, err := tx.Exec(ctx, `UPDATE groups SET state = $2 WHERE id = $1`, g.id, g.state); err != nil {
		return err
	}
	if err := s.Realtime.Publish(ctx, tx, who, realtime.GroupUpdated, realtime.Payload{"id": g.id}); err != nil {
		return err
	}
	return s.tell(ctx, tx, g)
}

func (s *Service) close(ctx context.Context, tx pgx.Tx, g *held, me uuid.UUID) error {
	if g.owner != me {
		return httpx.Conflict("not_group_owner", "Only the person who runs this group can close it. You can leave it.")
	}
	if g.state == "closed" {
		return nil
	}
	g.state = "closed"
	if _, err := tx.Exec(ctx, `UPDATE groups SET state = 'closed' WHERE id = $1`, g.id); err != nil {
		return err
	}
	if err := s.notices.Withdraw(ctx, tx, g.key("")); err != nil {
		return err
	}
	var conversation *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT (SELECT id FROM conversations WHERE group_id = $1)`, g.id).Scan(&conversation); err != nil {
		return err
	}
	if conversation != nil {
		if _, err := tx.Exec(ctx, `UPDATE activities SET state = 'cancelled' WHERE conversation_id = $1 AND state IN ('proposed', 'confirmed')`, conversation); err != nil {
			return err
		}
		if err := s.chat.Updated(ctx, tx, *conversation); err != nil {
			return err
		}
	}
	return s.tell(ctx, tx, g)
}

// Separate makes sure a block leaves the two people in no group together. The
// blocker steps out, or the blocked person is removed when the blocker runs the
// group. Someone only invited loses the invitation instead. Nobody is told why.
// The caller holds both contact locks.
func (s *Service) Separate(ctx context.Context, tx pgx.Tx, blocker, blocked uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT a.group_id FROM group_members a JOIN group_members b ON b.group_id = a.group_id
		WHERE a.profile_id = $1 AND b.profile_id = $2 AND a.state IN ('invited', 'joined') AND b.state IN ('invited', 'joined')
		ORDER BY a.group_id`, blocker, blocked)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		g, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.state == "closed" {
			continue
		}
		a, b := g.members[blocker].state, g.members[blocked].state
		drop := func(who uuid.UUID) error {
			if err := s.drop(ctx, tx, g, who); err != nil {
				return err
			}
			return s.Realtime.Publish(ctx, tx, who, realtime.GroupUpdated, realtime.Payload{"id": g.id})
		}
		switch {
		case a == "joined" && b == "joined" && g.owner == blocker:
			err = s.out(ctx, tx, g, blocked, "removed")
		case a == "joined" && b == "joined":
			err = s.out(ctx, tx, g, blocker, "left")
		case a == "joined" && b == "invited":
			err = drop(blocked)
		case a == "invited" && b == "joined":
			err = drop(blocker)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// LeaveAll takes someone out of every group, handing over the ones they run. Call
// it before deleting an account: removing the profile would delete its groups.
func (s *Service) LeaveAll(ctx context.Context, tx pgx.Tx, who uuid.UUID) error {
	if err := chat.LockContact(ctx, tx, who); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT group_id FROM group_members WHERE profile_id = $1 AND state = 'joined' ORDER BY group_id`, who)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		g, err := lock(ctx, tx, id)
		if err != nil {
			return err
		}
		if g.members[who].state == "joined" {
			if err := s.out(ctx, tx, g, who, "left"); err != nil {
				return err
			}
		}
	}
	return nil
}
