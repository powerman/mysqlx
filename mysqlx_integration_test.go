package mysqlx_test

import (
	"database/sql"
	"errors"
	"log"
	urlpkg "net/url"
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

	env := os.Getenv("MYSQLX_TEST_MYSQL_URL")
	if env == "" {
		t.Skip("set MYSQLX_TEST_MYSQL_URL to run this test, e.g. mysql://test:test@127.0.0.1:13306/gotest")
	}
	url, err := urlpkg.Parse(env)
	if err != nil {
		// The error itself contains the URL with a password.
		t.Fatalf("failed to parse MYSQLX_TEST_MYSQL_URL: %v", errors.Unwrap(err))
	}

	cfg, err = mysql.ParseDSN("tcp(" + url.Host + ")" + url.RequestURI())
	t.Nil(err, "failed to parse MYSQLX_TEST_MYSQL_URL")
	cfg.User = url.User.Username()
	cfg.Passwd, _ = url.User.Password()
	if cfg.Timeout == 0 {
		cfg.Timeout = 3 * time.Second
	}
	return cfg, "is MySQL running and ready at MYSQLX_TEST_MYSQL_URL=" + url.Redacted() + " ?"
}
