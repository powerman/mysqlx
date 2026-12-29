package mysqlx_test

import (
	"os"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/powerman/check"
	"github.com/powerman/gotest/testinit"

	"github.com/powerman/mysqlx"
)

func TestMain(m *testing.M) { testinit.Main(m) }

const envURL = "MYSQLX_TEST_MYSQL_URL"

// testConfig returns config of the MySQL server for integration tests.
// It skips the test if integration tests with MySQL are not enabled.
func testConfig(t *check.TB) *mysql.Config {
	t.Helper()

	url := os.Getenv(envURL)
	if url == "" {
		t.Skip("set " + envURL + " to run this test, e.g. mysql://test:test@127.0.0.1:13306/gotest")
	}
	cfg, err := mysqlx.ParseURL(url)
	t.Nil(err, "bad "+envURL)
	return cfg
}
