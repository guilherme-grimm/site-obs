package migrate_test

import (
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/guilherme-grimm/site-obs/internal/migrate"
	"github.com/guilherme-grimm/site-obs/internal/postgres"
)

func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx := t.Context()

	ctr, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithDatabase("site_obs"),
		tcpostgres.WithUsername("site_obs"),
		tcpostgres.WithPassword("site_obs"),
		tcpostgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)

	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := postgres.New(ctx, url)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return pool
}

func migration(up, down string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("-- +goose Up\n" + up + "\n-- +goose Down\n" + down + "\n")}
}

func TestUp(t *testing.T) {
	t.Parallel()

	pool := newPool(t)

	migrations := fstest.MapFS{
		"00001_create_probe.sql": migration(
			"create table probe (id bigint primary key);",
			"drop table probe;",
		),
		"00002_add_name.sql": migration(
			"alter table probe add column name text not null default '';",
			"alter table probe drop column name;",
		),
	}

	require.NoError(t, migrate.Up(t.Context(), pool, migrations))
	require.NoError(t, migrate.Up(t.Context(), pool, migrations), "second run must be a no-op")

	_, err := pool.Exec(t.Context(), "insert into probe (id, name) values (1, 'a')")
	require.NoError(t, err)

	var version int64
	require.NoError(t, pool.QueryRow(t.Context(), "select max(version_id) from goose_db_version").Scan(&version))
	assert.Equal(t, int64(2), version)

	var one int
	require.NoError(t, pool.QueryRow(t.Context(), "select 1").Scan(&one), "pool must stay open after Up")
}

func TestUpFailsOnBadMigration(t *testing.T) {
	t.Parallel()

	pool := newPool(t)

	migrations := fstest.MapFS{
		"00001_broken.sql": migration("create tabel nope ();", "select 1;"),
	}

	require.Error(t, migrate.Up(t.Context(), pool, migrations))

	var exists bool
	require.NoError(t, pool.QueryRow(t.Context(),
		"select exists (select 1 from goose_db_version where version_id = 1)").Scan(&exists))
	assert.False(t, exists, "failed migration must not be recorded")
}
