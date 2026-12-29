package mysqlx_test

import (
	"context"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/powerman/check"

	"github.com/powerman/mysqlx"
)

func TestParseURL(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)

	tests := []struct {
		url    string
		addr   string
		user   string
		pass   string
		dbName string
	}{
		{"mysql://", "127.0.0.1:3306", "", "", ""},
		{"mysql://host", "host:3306", "", "", ""},
		{"mysql://host:/db", "host:3306", "", "", "db"},
		{"mysql://u@[::1]:13306/db", "[::1]:13306", "u", "", "db"},
		{"mysql://u%40x:p%2F%3A%25@h:1/a%2Fb", "h:1", "u@x", "p/:%", "a/b"},
	}
	for _, tc := range tests {
		cfg, err := mysqlx.ParseURL(tc.url)
		t.Nil(err, tc.url)
		t.Equal(cfg.Net, "tcp", tc.url)
		t.Equal(cfg.Addr, tc.addr, tc.url)
		t.Equal(cfg.User, tc.user, tc.url)
		t.Equal(cfg.Passwd, tc.pass, tc.url)
		t.Equal(cfg.DBName, tc.dbName, tc.url)
	}
}

func TestParseURL_params(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)

	cfg, err := mysqlx.ParseURL("mysql://u:p@h/db?timeout=3s&loc=Etc/UTC&sql_mode=%27ANSI%27")
	t.Nil(err)
	t.Equal(cfg.DBName, "db")
	t.Equal(cfg.Timeout, 3*time.Second)
	t.Equal(cfg.Loc.String(), "Etc/UTC")
	t.DeepEqual(cfg.Params, map[string]string{"sql_mode": "'ANSI'"})
}

func TestParseURL_error(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)

	const (
		wantPrefix   = "must begin with mysql://"
		wantFragment = "# must be percent-encoded"
		wantUnclear  = "invalid host, port or params, or special characters in user, password, dbname or params"
		wantEncoding = "user, password and params must be percent-encoded"
		wantPort     = "port must be a number from 1 to 65535"
	)
	tests := []struct {
		url  string
		want string
	}{
		{"mysql://u:s3cret@h:port/db", `invalid port ":port" after host`},
		{"mysql://u:s3cret@h%zz/db", `invalid URL escape "%zz"`},
		{"mysql://u:s3cret/@h:port/db", wantUnclear},
		{"mysql://u:s3cret/@h/db", wantUnclear},
		{"mysql://u:s3cret?@h/db", wantUnclear},
		{"mysql://u:s3cret#@h/db", wantFragment},
		{"mysql://u:1#s3cret@h/db", wantFragment},
		{"mysql://u:p@h:s3cret/@h/db", wantUnclear},
		{"mysql://u:1?timeout=s3cret@h/db", wantUnclear},
		{"mysql://u:s3cret\n@h/db", wantEncoding},
		{"mysql://u:%s3cret@h/db", wantEncoding},
		{"mysql://h/a@%zz", wantUnclear},
		{"mysql://u:s3cret@h/db?timeout=soon", `invalid duration "soon"`},
		{"mysql://u:s3cret@h/db?a=%s3cret", wantEncoding},
		{"mysql://u:s3cret@h/db?a=s3cret\n", wantEncoding},
		{"mysql://u:s3cret@h:0/db", wantPort},
		{"mysql://u:s3cret@h:65536/db", wantPort},
		{"postgres://u:s3cret@h/db", wantPrefix},
		{"//u:s3cret@h/db", wantPrefix},
		{"mysql:u:s3cret@h/db", wantPrefix},
		{"mysql:/u:%s3cret@h/db", wantPrefix},
		{"", wantPrefix},
	}
	for _, tc := range tests {
		_, err := mysqlx.ParseURL(tc.url)
		t.Match(err, tc.want, tc.url)
		t.NotMatch(err, "s3", tc.url)
	}
}

func TestParseURL_errorNumericPassword(tt *testing.T) {
	tt.Parallel()
	t := check.Must(tt)

	_, err := mysqlx.ParseURL("mysql://u:123456/pass@h/db")
	t.Match(err, "port must be")
	t.NotMatch(err, "123456")
}

func TestEnsureTempDB_timeout(tt *testing.T) {
	tt.Parallel()

	// The server accepts a connection, but never replies.
	// It must be in memory, because time in synctest does not advance while waiting for a real network.
	const network = "mysqlx-test-silent"
	mysql.RegisterDialContext(network, func(context.Context, string) (net.Conn, error) {
		conn, _ := net.Pipe()
		return conn, nil
	})

	tests := []struct {
		cfgTimeout time.Duration
		ctxTimeout time.Duration
		want       time.Duration
	}{
		{0, 0, 3 * time.Second},
		{10 * time.Second, 0, 10 * time.Second},
		{0, 10 * time.Second, 10 * time.Second},
		{10 * time.Second, 5 * time.Second, 5 * time.Second},
		{5 * time.Second, 10 * time.Second, 5 * time.Second},
	}
	for _, tc := range tests {
		synctest.Test(tt, func(tt *testing.T) {
			t := check.Must(tt)

			ctx := t.Context()
			if tc.ctxTimeout != 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tc.ctxTimeout)
				defer cancel()
			}
			cfg := mysql.NewConfig()
			cfg.Net = network
			cfg.Addr = "silent"
			cfg.Timeout = tc.cfgTimeout

			start := time.Now()
			_, _, err := mysqlx.EnsureTempDB(ctx, t.Name(), cfg)
			t.Match(err, "failed to connect to silent: .*deadline exceeded")
			t.Equal(time.Since(start), tc.want)
		})
	}
}

func TestQuoteIdent(tt *testing.T) {
	tt.Parallel()
	t := check.T(tt).MustAll()

	tests := []struct {
		ident string
		want  string
	}{
		{"", "``"},
		{"db_name", "`db_name`"},
		{"a`b", "`a``b`"},
		{"``", "``````"},
		{`a"b'c\d`, "`a\"b'c\\d`"},
	}
	for _, tc := range tests {
		t.Equal(mysqlx.QuoteIdent(tc.ident), tc.want, tc.ident)
	}
}
