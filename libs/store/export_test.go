package store

import (
	"context"

	"ariga.io/atlas/sql/migrate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tanvoxyz/tanvo/libs/store/internal/db"
)

// PausedOrganizations lists the organizations the clock leaves out: moved
// out, read-only, or being moved in.
func PausedOrganizations(ctx context.Context, pool *pgxpool.Pool) ([]uuid.UUID, error) {
	return db.New(pool).ListPausedOrganizations(ctx)
}

// MigrateDir is [Migrate] on the migrations of dir instead of the embedded
// ones.
func MigrateDir(ctx context.Context, pool *pgxpool.Pool, dir migrate.Dir, opts ...MigrateOption) error {
	files, err := dir.Files()
	if err != nil {
		return err
	}
	sum, err := dir.Checksum()
	if err != nil {
		return err
	}
	return migrateFiles(ctx, pool, files, sum, opts...)
}
