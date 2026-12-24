package analytics

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"slices"
	"text/tabwriter"
	"time"
)

//go:embed report.sql
var shared string

// smallGroup is the fewest people a figure may describe. Below it the report says so
// instead of printing something that could point at one person.
const smallGroup = 5

type unit int

const (
	total   unit = iota // Num is a count
	share               // Num of Den, as a percentage
	ratio               // Num per Den
	hours               // Num is a median in hours
	usdEach             // Num US dollars per Den
	cad                 // Num is Canadian dollars
)

// Metric is one line. People is how many different members it describes.
type Metric struct {
	Key, Label string
	Num, Den   float64
	People     int
	unit       unit
}

type Section struct {
	Title   string
	Metrics []Metric
}

type Report struct {
	From, To    time.Time
	TestMembers bool
	Sections    []Section
}

type definition struct {
	key, label string
	unit       unit
	sql        string // selects num, den and people
}

const twoPeople = `(SELECT count(DISTINCT x) FROM %[1]s, LATERAL (VALUES (a_id), (b_id)) v(x) WHERE %[2]s)`

func retention(day int) definition {
	return definition{fmt.Sprintf("retention_d%d", day), fmt.Sprintf("Returned on day %d", day), share, fmt.Sprintf(`
		SELECT count(*) FILTER (WHERE EXISTS (SELECT 1 FROM acts WHERE acts.profile_id = p.id
				AND at >= p.created_at + interval '%[1]d days' AND at < p.created_at + interval '%[2]d days')), count(*), count(*)
		FROM people p WHERE p.created_at >= $1 - interval '%[2]d days' AND p.created_at < $2 - interval '%[2]d days'`, day, day+1)}
}

func ofCohort(key, label, condition string) definition {
	return definition{key, label, share, `SELECT count(*) FILTER (WHERE ` + condition + `), count(*), count(*) FROM cohort c`}
}

var definitions = []struct {
	title string
	rows  []definition
}{
	{"North Star", []definition{
		{"meaningful_per_active", "Meaningful human connections per active member", ratio,
			`SELECT (SELECT count(*) FROM meaningful WHERE at >= $1 AND at < $2), count(*), count(*) FROM active`},
		{"meaningful", "Meaningful human connections", total,
			`SELECT count(*), 0, ` + fmt.Sprintf(twoPeople, "meaningful", "at >= $1 AND at < $2") + ` FROM meaningful WHERE at >= $1 AND at < $2`},
		{"active", "Active members", total, `SELECT count(*), 0, count(*) FROM active`},
	}},
	{"Activation, of members who joined in this period", []definition{
		{"joined", "Joined", total, `SELECT count(*), 0, count(*) FROM cohort`},
		ofCohort("personality", "Finished the personality step", `EXISTS (SELECT 1 FROM personality_results r WHERE r.profile_id = c.id)`),
		ofCohort("agent", "Created their agent", `EXISTS (SELECT 1 FROM agents a WHERE a.profile_id = c.id)`),
		ofCohort("onboarded", "Finished onboarding", `EXISTS (SELECT 1 FROM profiles f WHERE f.id = c.id AND f.onboarding_step = 'done')`),
		ofCohort("first_intention", "Started a first intention", `EXISTS (SELECT 1 FROM intentions i WHERE i.profile_id = c.id AND i.activated_at IS NOT NULL)`),
		{"hours_to_discovery", "Median time to first discovery", hours, `
			SELECT COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY h), 0), 0, count(*) FROM (
				SELECT extract(epoch FROM min(d.created_at) - c.created_at)::float8 / 3600 AS h
				FROM cohort c JOIN discoveries d ON d.profile_id = c.id JOIN people o ON o.id = d.other_id
				WHERE d.created_at < $2 GROUP BY c.id, c.created_at) t`},
		{"hours_to_connection", "Median time to first connection", hours, `
			SELECT COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY h), 0), 0, count(*) FROM (
				SELECT extract(epoch FROM min(p.created_at) - c.created_at)::float8 / 3600 AS h
				FROM cohort c JOIN pairs p ON c.id IN (p.a_id, p.b_id)
				WHERE p.created_at < $2 GROUP BY c.id, c.created_at) t`},
	}},
	{"Discovery", []definition{
		{"discoveries", "Discoveries delivered", total, `SELECT count(*), 0, count(DISTINCT profile_id) FROM decided`},
		{"discovery_acceptance", "Accepted, of those decided", share, `
			SELECT count(*) FILTER (WHERE status IN ('accepted', 'connected')), count(*), count(DISTINCT profile_id)
			FROM decided WHERE status IN ('accepted', 'connected', 'passed')`},
		{"serendipity_acceptance", "Accepted, of unexpected discoveries decided", share, `
			SELECT count(*) FILTER (WHERE status IN ('accepted', 'connected')), count(*), count(DISTINCT profile_id)
			FROM decided WHERE status IN ('accepted', 'connected', 'passed') AND kind = 'serendipitous'`},
		{"mutual_acceptance", "Accepted by both, of introductions one person accepted", share, `
			SELECT count(*) FILTER (WHERE a_decision = 'accepted' AND b_decision = 'accepted'), count(*), ` +
			fmt.Sprintf(twoPeople, "introduced", "true") + ` FROM introduced`},
		{"follow_ups", "Follow-up questions per discovery", ratio, `
			SELECT count(*), (SELECT count(*) FROM decided), count(DISTINCT u.profile_id) FROM usage_receipts u JOIN people p ON p.id = u.profile_id
			WHERE u.kind = 'investigation' AND u.created_at >= $1 AND u.created_at < $2`},
	}},
	{"Conversation", []definition{
		{"connections", "New connections", total, `SELECT count(*), 0, ` +
			fmt.Sprintf(twoPeople, "pairs", "created_at >= $1 AND created_at < $2") + ` FROM pairs WHERE created_at >= $1 AND created_at < $2`},
		{"reciprocal_chat", "Both people wrote, of new connections", share, `
			SELECT count(*) FILTER (WHERE (SELECT count(DISTINCT m.sender_id) FROM messages m WHERE m.conversation_id = p.conversation_id) = 2),
				count(*), ` + fmt.Sprintf(twoPeople, "pairs", "created_at >= $1 AND created_at < $2") + `
			FROM pairs p WHERE created_at >= $1 AND created_at < $2`},
		{"groups", "Groups formed", total, `
			SELECT count(DISTINCT g.id), 0, count(DISTINCT m.profile_id) FROM groups g
			JOIN people o ON o.id = g.owner_id JOIN group_members m ON m.group_id = g.id AND m.state = 'joined'
			WHERE g.state = 'active' AND g.created_at >= $1 AND g.created_at < $2`},
		{"activities", "Shared activities confirmed", total, `
			SELECT count(DISTINCT x.id), 0, count(DISTINCT r.profile_id) FROM activities x JOIN people o ON o.id = x.proposed_by
			JOIN activity_responses r ON r.activity_id = x.id AND r.response = 'yes'
			WHERE x.state IN ('confirmed', 'done') AND x.starts_at >= $1 AND x.starts_at < $2`},
	}},
	{"Retention, of members old enough to measure", []definition{
		retention(1), retention(7), retention(30), retention(90),
		{"weekly_active", "Active in the last 7 days", total, `
			SELECT count(DISTINCT profile_id), 0, count(DISTINCT profile_id) FROM acts WHERE at >= $2 - interval '7 days' AND at < $2`},
	}},
	{"Safety", []definition{
		{"reports", "Reports per active member", ratio, `
			SELECT count(*), (SELECT count(*) FROM active), count(DISTINCT r.reporter_id) FROM reports r JOIN people p ON p.id = r.reporter_id
			WHERE r.created_at >= $1 AND r.created_at < $2`},
		{"blocks", "Blocks per active member", ratio, `
			SELECT count(*), (SELECT count(*) FROM active), count(DISTINCT b.blocker_id) FROM blocks b JOIN people p ON p.id = b.blocker_id
			WHERE b.created_at >= $1 AND b.created_at < $2`},
		{"hours_to_moderation", "Median time to first moderation action", hours, `
			SELECT COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY h), 0), 0, count(DISTINCT reporter_id) FROM (
				SELECT r.reporter_id, extract(epoch FROM min(a.created_at) - r.created_at)::float8 / 3600 AS h
				FROM reports r JOIN people p ON p.id = r.reporter_id JOIN moderation_actions a ON a.report_id = r.id
				WHERE r.created_at >= $1 AND r.created_at < $2 GROUP BY r.id) t`},
	}},
	{"Business", []definition{
		{"conversion", "Paying now, of active members", share, `
			SELECT count(*) FILTER (WHERE profile_id IN (SELECT profile_id FROM paying)), count(*), count(*) FROM active`},
		{"mrr", "Monthly recurring revenue now", cad, `SELECT count(*) * 9.99, 0, count(*) FROM paying`},
		{"churn", "Premium ended, of those who had it", share, `
			WITH gone AS (SELECT DISTINCT e.profile_id FROM analytics_events e JOIN people p ON p.id = e.profile_id
				WHERE e.name = 'premium_ended' AND e.created_at >= $1 AND e.created_at < $2)
			SELECT (SELECT count(*) FROM gone WHERE profile_id NOT IN (SELECT profile_id FROM paying)), count(*), count(*)
			FROM (SELECT profile_id FROM gone UNION SELECT profile_id FROM paying) t`},
		{"inference_per_active", "Language model cost per active member", usdEach, `
			SELECT COALESCE(sum(u.cost_micros), 0)::float8 / 1e6, (SELECT count(*) FROM active), (SELECT count(*) FROM active)
			FROM inference_usage u JOIN people p ON p.id = u.profile_id WHERE u.created_at >= $1 AND u.created_at < $2`},
		{"inference_per_meaningful", "Language model cost per meaningful connection", usdEach, `
			SELECT COALESCE(sum(u.cost_micros), 0)::float8 / 1e6, (SELECT count(*) FROM meaningful WHERE at >= $1 AND at < $2),
				(SELECT count(*) FROM active)
			FROM inference_usage u JOIN people p ON p.id = u.profile_id WHERE u.created_at >= $1 AND u.created_at < $2`},
	}},
}

// Report measures the window from from up to, not including, to. Deleted accounts are
// absent from every figure, including past ones.
func (s *Service) Report(ctx context.Context, from, to time.Time, testMembers bool) (Report, error) {
	var byMembers []string
	for name, e := range events {
		if e.member {
			byMembers = append(byMembers, name)
		}
	}
	slices.Sort(byMembers)
	r := Report{From: from, To: to, TestMembers: testMembers}
	for _, d := range definitions {
		section := Section{Title: d.title}
		for _, def := range d.rows {
			m := Metric{Key: def.key, Label: def.label, unit: def.unit}
			err := s.DB.QueryRow(ctx, shared+`SELECT num::float8, den::float8, n::int FROM (`+def.sql+`) AS m(num, den, n)`,
				from, to, testMembers, byMembers).Scan(&m.Num, &m.Den, &m.People)
			if err != nil {
				return Report{}, fmt.Errorf("report %s: %w", def.key, err)
			}
			section.Metrics = append(section.Metrics, m)
		}
		r.Sections = append(r.Sections, section)
	}
	return r, nil
}

// Get finds a metric by key.
func (r Report) Get(key string) (Metric, bool) {
	for _, s := range r.Sections {
		for _, m := range s.Metrics {
			if m.Key == key {
				return m, true
			}
		}
	}
	return Metric{}, false
}

// String formats a metric and hides anything about fewer than five people, including a
// share so close to none or all that it singles out the few exceptions.
func (m Metric) String() string {
	if m.People == 0 && m.Num == 0 {
		if m.Den == 0 && m.unit != total {
			return "nothing to measure"
		}
		return "0"
	}
	if m.People < smallGroup {
		return fmt.Sprintf("hidden: fewer than %d people", smallGroup)
	}
	switch m.unit {
	case share:
		few, rest := m.Num, m.Den-m.Num
		if (few > 0 && few < smallGroup) || (rest > 0 && rest < smallGroup) {
			return fmt.Sprintf("hidden: fewer than %d on one side of %.0f", smallGroup, m.Den)
		}
		return fmt.Sprintf("%.0f%% (%.0f of %.0f)", 100*m.Num/m.Den, m.Num, m.Den)
	case ratio, usdEach:
		if m.Den == 0 {
			return "nothing to measure"
		}
		if m.unit == usdEach {
			return fmt.Sprintf("US$%.4f", m.Num/m.Den)
		}
		return fmt.Sprintf("%.2f (%.0f for %.0f)", m.Num/m.Den, m.Num, m.Den)
	case hours:
		return fmt.Sprintf("%.1f hours", m.Num)
	case cad:
		return fmt.Sprintf("CA$%.2f", m.Num)
	}
	return fmt.Sprintf("%.0f", m.Num)
}

func (r Report) Print(w io.Writer) error {
	who := "Test members are not counted."
	if r.TestMembers {
		who = "TEST MEMBERS ARE COUNTED. Do not use these figures to describe real people."
	}
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(t, "Say Hi For Me success report\n%s to %s UTC\n%s\n", r.From.UTC().Format("2006-01-02 15:04"), r.To.UTC().Format("2006-01-02 15:04"), who)
	for _, s := range r.Sections {
		fmt.Fprintf(t, "\n%s\n", s.Title)
		for _, m := range s.Metrics {
			fmt.Fprintf(t, "  %s\t%s\n", m.Label, m)
		}
	}
	return t.Flush()
}
