package entitlement

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Limits is what one plan includes.
type Limits struct {
	ActiveIntentions int
	AgentMessages    int           // per month
	Discoveries      int           // proactive, per month
	Investigations   int           // follow-up questions, per month
	Explorations     int           // background searches, per week
	ExploreEvery     time.Duration // between background searches for one intention
}

// Policy is the one table of plan limits.
type Policy struct{ Free, Premium Limits }

// DefaultPolicy comes from docs/business.md and docs/decisions.md. Premium
// discoveries and explorations are described to members as unlimited, so those two
// numbers are fair-use ceilings against runaway cost.
var DefaultPolicy = Policy{
	Free: Limits{ActiveIntentions: 1, AgentMessages: 100, Discoveries: 3, Investigations: 10,
		Explorations: 1, ExploreEvery: 7 * 24 * time.Hour},
	Premium: Limits{ActiveIntentions: 10, AgentMessages: 3000, Discoveries: 300, Investigations: 300,
		Explorations: 300, ExploreEvery: 6 * time.Hour},
}

// PolicyFrom starts from DefaultPolicy and applies FREE_* and PREMIUM_* variables:
// ACTIVE_INTENTIONS, AGENT_MESSAGES, DISCOVERIES, INVESTIGATIONS, EXPLORATIONS and
// EXPLORE_EVERY_HOURS, for example FREE_DISCOVERIES=5.
func PolicyFrom(getenv func(string) string) (Policy, error) {
	p := DefaultPolicy
	var errs []error
	for _, plan := range []struct {
		prefix string
		l      *Limits
	}{{"FREE_", &p.Free}, {"PREMIUM_", &p.Premium}} {
		hours := int(plan.l.ExploreEvery / time.Hour)
		for _, v := range []struct {
			name string
			to   *int
			min  int
		}{
			{"ACTIVE_INTENTIONS", &plan.l.ActiveIntentions, 1},
			{"AGENT_MESSAGES", &plan.l.AgentMessages, 0},
			{"DISCOVERIES", &plan.l.Discoveries, 0},
			{"INVESTIGATIONS", &plan.l.Investigations, 0},
			{"EXPLORATIONS", &plan.l.Explorations, 0},
			{"EXPLORE_EVERY_HOURS", &hours, 1},
		} {
			raw := strings.TrimSpace(getenv(plan.prefix + v.name))
			if raw == "" {
				continue
			}
			n, err := strconv.Atoi(raw)
			if err != nil || n < v.min || n > 1_000_000 {
				errs = append(errs, fmt.Errorf("%s%s must be a whole number from %d to 1000000", plan.prefix, v.name, v.min))
				continue
			}
			*v.to = n
		}
		plan.l.ExploreEvery = time.Duration(hours) * time.Hour
	}
	return p, errors.Join(errs...)
}

func (p Policy) limits(plan string) Limits {
	if plan == Premium {
		return p.Premium
	}
	return p.Free
}

func known(kind string) bool {
	switch kind {
	case Intention, AgentMessage, ProactiveDiscovery, Investigation, Exploration:
		return true
	}
	return false
}

// cap is the number Consume enforces.
func (p Policy) cap(plan, kind string) int {
	l := p.limits(plan)
	switch kind {
	case Intention:
		return l.ActiveIntentions
	case AgentMessage:
		return l.AgentMessages
	case ProactiveDiscovery:
		return l.Discoveries
	case Investigation:
		return l.Investigations
	case Exploration:
		return l.Explorations
	}
	return 0
}

func unlimited(plan, kind string) bool {
	return plan == Premium && (kind == ProactiveDiscovery || kind == Exploration)
}

// shown is the limit a member sees. nil is unlimited, subject to fair use.
func (p Policy) shown(plan, kind string) *int {
	if unlimited(plan, kind) {
		return nil
	}
	n := p.cap(plan, kind)
	return &n
}

// message says what ran out, when it returns and what the member can do now.
func (p Policy) message(plan, kind string, limit int, now time.Time) string {
	_, end := period(kind, now)
	resets := end.Format("January 2")
	if kind == Intention {
		first := fmt.Sprintf("Your plan includes %s at a time.", count(limit, "active intention", "active intentions"))
		if plan == Premium {
			return first + " Pause or finish one to start this one."
		}
		return first + fmt.Sprintf(" Pause it to start this one, or keep up to %d active with Premium.", p.Premium.ActiveIntentions)
	}
	var what, more string
	switch kind {
	case AgentMessage:
		what = "sent your agent " + count(limit, "message", "messages")
		more = fmt.Sprintf("Premium includes %d a month.", p.Premium.AgentMessages)
	case ProactiveDiscovery:
		what = "received " + count(limit, "discovery", "discoveries") + " your agent went looking for"
		more = "Your agent can keep exploring with Premium."
	case Investigation:
		what = "used " + count(limit, "follow-up question", "follow-up questions")
		more = fmt.Sprintf("Premium includes %d a month.", p.Premium.Investigations)
	case Exploration:
		if plan == Premium {
			return fmt.Sprintf("Your agent has explored as much as it can this week. It starts again on %s.", resets)
		}
		return fmt.Sprintf("Your agent has done its background search for this week. The next one is on or after %s. Premium explores continuously.", resets)
	}
	if plan == Premium {
		return fmt.Sprintf("You have %s this month, which is the fair-use limit. It resets on %s.", what, resets)
	}
	return fmt.Sprintf("You have %s this month. This resets on %s. %s", what, resets, more)
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
