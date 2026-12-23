package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"alter/internal/platform/config"
	"alter/internal/platform/db"
)

// Status prints the health summary. It returns an error when something needs
// attention, so a scheduled run can raise an alarm.
func Status(ctx context.Context, cfg config.Config, w io.Writer) error {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("the database does not answer")
	}
	defer pool.Close()
	limit := 50.0 // the default in internal/llm
	if v, err := strconv.ParseFloat(os.Getenv("LLM_MONTHLY_USD"), 64); err == nil && v > 0 {
		limit = v
	}
	r, err := Read(ctx, pool, cfg, limit)
	if err != nil {
		return err
	}
	if err := r.Print(w); err != nil {
		return err
	}
	if n := len(r.Problems()); n > 0 {
		return fmt.Errorf("%d to look at", n)
	}
	return nil
}

const filesUsage = "usage: alter files save|empty|load|check [DIR]"

// Files copies stored files for backup and restore. It reads only the S3 settings.
func Files(ctx context.Context, args []string, w io.Writer) error {
	if len(args) == 0 || (len(args) != 2) != (args[0] == "empty") {
		return errors.New(filesUsage)
	}
	region := os.Getenv("S3_REGION")
	if region == "" {
		region = "us-east-1"
	}
	style := os.Getenv("S3_URL_STYLE")
	if style != "" && style != "path" && style != "virtual" {
		return errors.New("S3_URL_STYLE must be path or virtual")
	}
	b, err := OpenBucket(config.S3{Endpoint: os.Getenv("S3_ENDPOINT"), Region: region, Bucket: os.Getenv("S3_BUCKET"),
		AccessKey: os.Getenv("S3_ACCESS_KEY_ID"), SecretKey: os.Getenv("S3_SECRET_ACCESS_KEY"), Virtual: style == "virtual"})
	if err != nil {
		return err
	}
	switch args[0] {
	case "save":
		n, size, err := b.Save(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%d files saved, %d bytes\n", n, size)
		return nil
	case "empty":
		ok, err := b.Empty(ctx)
		if err == nil && !ok {
			err = errors.New("the target bucket already holds files")
		}
		return err
	case "load":
		n, err := b.Load(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%d files stored\n", n)
		return nil
	case "check":
		n, err := b.Check(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "%d files have the same checksum and type as the backup\n", n)
		return nil
	}
	return errors.New(filesUsage)
}

const deletionsUsage = "usage: alter deletions reapply < LIST | alter deletions check-sign-ins [--apply]"

// Deletions keeps erased members erased after a restore.
func Deletions(ctx context.Context, args []string, in io.Reader, w io.Writer) error {
	apply := len(args) == 2 && args[0] == "check-sign-ins" && args[1] == "--apply"
	if !apply && (len(args) != 1 || (args[0] != "reapply" && args[0] != "check-sign-ins")) {
		return errors.New(deletionsUsage)
	}
	var list []Deletion
	var cfg config.Config
	var err error
	address := os.Getenv("DATABASE_URL")
	if args[0] == "reapply" {
		if address == "" {
			return errors.New("DATABASE_URL is required")
		}
		if list, err = ReadDeletions(in); err != nil {
			return err
		}
	} else {
		if cfg, err = config.Load(); err != nil {
			return err
		}
		address = cfg.DatabaseURL
	}
	pool, err := db.Open(ctx, address)
	if err != nil {
		return err
	}
	defer pool.Close()
	if args[0] == "check-sign-ins" {
		var checked int
		if list, checked, err = WithoutSignIn(ctx, pool, cfg.Auth, &http.Client{Timeout: 15 * time.Second}); err != nil {
			return err
		}
		fmt.Fprintf(w, "%d members checked, %d have no sign-in any more\n", checked, len(list))
		if len(list) == 0 {
			return nil
		}
		if !apply {
			fmt.Fprintln(w, "Nothing was changed. If that number looks right, run the command again with --apply to erase them.")
			return nil
		}
	}
	back, err := Reapply(ctx, pool, list)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "%d deletions recorded, %d members had come back and are hidden now. The worker erases them when it starts.\n", len(list), back)
	return nil
}
