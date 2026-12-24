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
	AgentMessages    int // per month
	Investigations   int // follow-up questions, per month
}

// Policy is the one table of plan limits.
type Policy struct{ Free, Premium Limits }

// DefaultPolicy comes from docs/business.md and docs/decisions.md.
// Searching and introductions are unlimited on both plans.
var DefaultPolicy = Policy{
	Free:    Limits{ActiveIntentions: 1, AgentMessages: 100, Investigations: 10},
	Premium: Limits{ActiveIntentions: 10, AgentMessages: 3000, Investigations: 300},
}

// PolicyFrom starts from DefaultPolicy and applies FREE_* and PREMIUM_* variables:
// ACTIVE_INTENTIONS, AGENT_MESSAGES and INVESTIGATIONS.
func PolicyFrom(getenv func(string) string) (Policy, error) {
	p := DefaultPolicy
	var errs []error
	for _, plan := range []struct {
		prefix string
		l      *Limits
	}{{"FREE_", &p.Free}, {"PREMIUM_", &p.Premium}} {
		for _, v := range []struct {
			name string
			to   *int
			min  int
		}{
			{"ACTIVE_INTENTIONS", &plan.l.ActiveIntentions, 1},
			{"AGENT_MESSAGES", &plan.l.AgentMessages, 0},
			{"INVESTIGATIONS", &plan.l.Investigations, 0},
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
	case Intention, AgentMessage, ProactiveDiscovery, Investigation:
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
	case Investigation:
		return l.Investigations
	}
	return 0
}

// message says what ran out, when it returns and what the member can do now.
func (p Policy) message(plan, kind string, limit int, now time.Time) string {
	_, end := month(now)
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
	case Investigation:
		what = "used " + count(limit, "follow-up question", "follow-up questions")
		more = fmt.Sprintf("Premium includes %d a month.", p.Premium.Investigations)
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
