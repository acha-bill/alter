// The operator process serves only the private Railway network.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alter/internal/admin"
	"alter/internal/adminops"
	"alter/internal/platform/db"
)

func main() {
	if err := run(); err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if os.Getenv("ADMIN_SETUP_URL") != "" || os.Getenv("DATABASE_URL") == "" {
		return errors.New("invalid runtime credentials")
	}
	pool, err := db.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("admin database connection failed")
	}
	defer pool.Close()
	var restricted bool
	err = pool.QueryRow(ctx, `SELECT current_user='sayhi_admin' AND NOT rolsuper AND NOT rolcreaterole AND NOT rolcreatedb AND NOT rolbypassrls AND NOT has_column_privilege('messages','body','SELECT') AND NOT has_table_privilege('admin_audit','DELETE') FROM pg_roles WHERE rolname=current_user`).Scan(&restricted)
	if err != nil || !restricted {
		return errors.New("expected a restricted admin database role")
	}
	mux := http.NewServeMux()
	adminops.Register(mux, pool, admin.Actor, admin.Audit)
	h, err := admin.New(ctx, pool, os.Getenv("ACCESS_ISSUER"), os.Getenv("ACCESS_AUDIENCE"), os.Getenv("ADMIN_ORIGIN"), mux)
	if err != nil {
		return err
	}
	addr := ":" + os.Getenv("PORT")
	if addr == ":" {
		addr = ":8080"
	}
	srv := http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 64 << 10}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("admin API ready")
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return errors.New("admin listener failed")
	}
	return nil
}
