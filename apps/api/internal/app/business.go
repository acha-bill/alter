package app

import (
	"context"
	"errors"
	"flag"
	"io"
	"time"

	"alter/internal/analytics"
	"alter/internal/billing"
)

// Report prints the success metrics for the days up to now.
func (a *App) Report(ctx context.Context, args []string, w io.Writer) error {
	flags := flag.NewFlagSet("report", flag.ContinueOnError)
	days := flags.Int("days", 30, "how many days to report on")
	tests := flags.Bool("include-test-members", false, "count synthetic members too")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *days < 1 || *days > 366 || flags.NArg() > 0 {
		return errors.New("usage: alter report [--days 1..366] [--include-test-members]")
	}
	to := a.Deps.Clock()
	r, err := analytics.New(a.Deps).Report(ctx, to.Add(-time.Duration(*days)*24*time.Hour), to, *tests)
	if err != nil {
		return err
	}
	return r.Print(w)
}

// Premium switches a local member's plan without Stripe.
func (a *App) Premium(ctx context.Context, args []string) error {
	if len(args) != 2 || (args[0] != "on" && args[0] != "off") {
		return errors.New("usage: alter premium on|off EMAIL")
	}
	for _, m := range a.Modules {
		if b, ok := m.(*billing.Service); ok {
			return b.SetPremium(ctx, args[1], args[0] == "on")
		}
	}
	return errors.New("billing is not registered")
}
