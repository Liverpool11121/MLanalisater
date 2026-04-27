package postgres

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func ApplyMigrations(ctx context.Context, dsn string, migrationsDir string) error {
	client, err := NewClient(dsn)
	if err != nil {
		return err
	}

	if err := client.Exec(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
    filename TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`); err != nil {
		return err
	}

	appliedRaw, err := client.QuerySingleString(ctx, "SELECT COALESCE(string_agg(filename, ',' ORDER BY filename), '') FROM schema_migrations")
	if err != nil {
		return err
	}
	applied := map[string]struct{}{}
	if appliedRaw != "" {
		for _, name := range strings.Split(appliedRaw, ",") {
			applied[name] = struct{}{}
		}
	}

	entries, err := filepath.Glob(filepath.Join(migrationsDir, "*.sql"))
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("no migration files found in %q", migrationsDir)
	}
	sort.Strings(entries)

	for _, path := range entries {
		filename := filepath.Base(path)
		if _, ok := applied[filename]; ok {
			continue
		}

		payload, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(payload)) == "" {
			continue
		}

		if err := client.Exec(ctx, string(payload)); err != nil {
			return fmt.Errorf("apply migration %s: %w", filename, err)
		}
		if err := client.Exec(ctx, fmt.Sprintf(
			"INSERT INTO schema_migrations (filename) VALUES (%s) ON CONFLICT (filename) DO NOTHING",
			sqlString(filename),
		)); err != nil {
			return fmt.Errorf("record migration %s: %w", filename, err)
		}
	}

	return nil
}
