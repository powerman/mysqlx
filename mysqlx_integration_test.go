package mysqlx_test

import (
	"database/sql"
	"log"
	"os"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/powerman/check"

	"github.com/powerman/mysqlx"
)

func TestEnsureTempDB(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)
	cfg, hint := integrationConfig(t)

	tempCfg, cleanup, err := mysqlx.EnsureTempDB(log.New(t.Output(), "", 0), "", cfg)
	t.Nil(err, hint)
	t.Cleanup(cleanup)
	t.HasSuffix(tempCfg.DBName, "_github_com_powerman_mysqlx_test")
}

func TestEnsureTempDB_suffix(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)
	cfg, hint := integrationConfig(t)

	tempCfg, cleanup, err := mysqlx.EnsureTempDB(log.New(t.Output(), "", 0), t.Name(), cfg)
	t.Nil(err, hint)
	t.HasSuffix(tempCfg.DBName, "_"+t.Name())

	db, err := sql.Open("mysql", tempCfg.FormatDSN())
	t.Nil(err)
	t.Cleanup(func() { db.Close() })
	_, err = db.ExecContext(t.Context(), "CREATE TABLE a (id INT)")
	t.Nil(err)

	cleanup()
	_, err = db.ExecContext(t.Context(), "CREATE TABLE b (id INT)")
	t.Match(err, "Unknown database")
}

// integrationConfig returns config of the MySQL server for integration tests.
// It skips the test if the user did not ask to run integration tests.
// Use hint as a message for a failure to connect to the server.
func integrationConfig(t *check.TB) (cfg *mysql.Config, hint string) {
	t.Helper()

	url := os.Getenv("MYSQLX_TEST_MYSQL_URL")
	if url == "" {
		t.Skip("set MYSQLX_TEST_MYSQL_URL to run this test, e.g. mysql://test:test@127.0.0.1:13306/gotest")
	}
	cfg, err := mysqlx.ParseURL(url)
	t.Nil(err, "bad MYSQLX_TEST_MYSQL_URL")
	if cfg.Timeout == 0 {
		cfg.Timeout = 3 * time.Second
	}
	return cfg, "is MySQL from MYSQLX_TEST_MYSQL_URL running and ready at " + cfg.Addr + " ?"
}
