package mysqlx_test

import (
	"testing"
	"time"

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

	tests := []struct {
		url  string
		want string
	}{
		{"mysql://u:s3cret@h:port/db", "invalid port"},
		{"postgres://u:s3cret@h/db", `must be mysql: "postgres"`},
		{"mysql://u:s3cret@h/db?timeout=soon", "invalid duration"},
	}
	for _, tc := range tests {
		_, err := mysqlx.ParseURL(tc.url)
		t.Match(err, tc.want, tc.url)
		t.NotMatch(err, "s3cret", tc.url)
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
