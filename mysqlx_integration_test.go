package mysqlx_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/powerman/check"

	"github.com/powerman/mysqlx"
)

func TestEnsureTempDB(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)
	cfg := testConfig(t)
	cfg.Collation = "utf8mb4_unicode_ci"
	origDBName := cfg.DBName

	ctx, cancel := context.WithCancel(t.Context())
	tempCfg, cleanup, err := mysqlx.EnsureTempDB(ctx, t.Name(), cfg)
	t.Nil(err, "check "+envURL)
	t.Equal(cfg.DBName, origDBName)
	want := cfg.Clone()
	want.DBName = tempCfg.DBName
	t.DeepEqual(tempCfg, want)
	t.HasPrefix(tempCfg.DBName, cfg.DBName+"_")
	t.Match(tempCfg.DBName, `_[0-9a-f]{12}_.*/mysqlx_test\.TestEnsureTempDB$`)

	db := openDB(t, tempCfg)
	var dbName, collation string
	t.Nil(db.QueryRowContext(t.Context(), `SELECT DATABASE(), @@collation_database`).Scan(&dbName, &collation))
	t.Equal(dbName, tempCfg.DBName)
	t.Equal(collation, cfg.Collation)

	cancel()
	t.Nil(cleanup())
	t.Match(openDB(t, tempCfg).PingContext(t.Context()), "Unknown database")
}

func TestEnsureTempDB_exists(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)
	cfg := testConfig(t)

	tempCfg, cleanupOld, err := mysqlx.EnsureTempDB(t.Context(), t.Name(), cfg)
	t.Nil(err, "check "+envURL)
	_, err = openDB(t, tempCfg).ExecContext(t.Context(), `CREATE TABLE a (id INT)`)
	t.Nil(err)

	tempCfg, cleanup, err := mysqlx.EnsureTempDB(t.Context(), t.Name(), cfg)
	t.Nil(err, "check "+envURL)
	_, err = openDB(t, tempCfg).ExecContext(t.Context(), `CREATE TABLE a (id INT)`)
	t.Nil(err)

	t.Nil(cleanup())
	t.Match(cleanupOld(), "failed to drop temporary db: .* database doesn't exist")
}

func TestEnsureTempDB_similarNames(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)
	cfg := testConfig(t)

	// Its DBName is so long that it must be shortened too.
	longCfg, cleanupLong, err := mysqlx.EnsureTempDB(t.Context(), t.Name(), cfg)
	t.Nil(err, "check "+envURL)
	t.Cleanup(func() { t.Nil(cleanupLong()) })

	long := strings.Repeat("x", 64)
	tests := []struct {
		cfg    *mysql.Config
		suffix string
	}{
		{cfg, long + "a"},
		{cfg, long + "b"},
		{cfg, "a" + long},
		{cfg, "b" + long},
		{cfg, strings.Repeat("ы", 32)}, // Either this or the next one is cut inside a rune.
		{cfg, strings.Repeat("ы", 32) + "a"},
		{cfg, "😀"}, // MySQL replaces such symbols by "?".
		{cfg, "😁"},
		{longCfg, "a"},
		{longCfg, "b"},
	}
	seen := make(map[string]bool)
	for _, tc := range tests {
		tempCfg, cleanup, err := mysqlx.EnsureTempDB(t.Context(), tc.suffix, tc.cfg)
		t.Nil(err, tc.suffix)
		t.Cleanup(func() { t.Nil(cleanup(), tc.suffix) })
		t.False(seen[tempCfg.DBName], tempCfg.DBName)
		seen[tempCfg.DBName] = true

		var dbName string
		t.Nil(openDB(t, tempCfg).QueryRowContext(t.Context(), `SELECT DATABASE()`).Scan(&dbName))
		t.Equal(dbName, tempCfg.DBName)
	}
}

func openDB(t *check.TB, cfg *mysql.Config) *sql.DB {
	t.Helper()

	db, err := sql.Open("mysql", cfg.FormatDSN())
	t.Nil(err)
	t.Cleanup(func() { t.Nil(db.Close()) })
	return db
}
