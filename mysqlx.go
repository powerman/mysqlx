// Package mysqlx provide helpers for use with Go MySQL driver github.com/go-sql-driver/mysql.
package mysqlx

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	urlpkg "net/url"
	"regexp"
	"runtime"
	"strings"

	"github.com/go-sql-driver/mysql"
)

var errURLScheme = errors.New("URL scheme must be mysql")

var reIdentUnsafe = regexp.MustCompile(`[^0-9a-zA-Z$_]`)

// ParseURL parses a URL like mysql://user:pass@host:port/dbname?param=value.
//
// It supports the same params as [mysql.ParseDSN].
// User, password and database name must be percent-encoded, as usual in a URL.
//
// Returned error does not include the URL, because it may contain a password.
func ParseURL(rawURL string) (*mysql.Config, error) {
	url, err := urlpkg.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", errors.Unwrap(err)) // Drop the URL.
	}
	if url.Scheme != "mysql" {
		return nil, fmt.Errorf("%w: %q", errURLScheme, url.Scheme)
	}

	// ParseDSN looks for the last slash to find params.
	params := strings.ReplaceAll(url.RawQuery, "/", "%2F")
	cfg, err := mysql.ParseDSN("tcp(" + url.Host + ")/?" + params)
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}
	// ParseDSN does not percent-decode user and password.
	cfg.User = url.User.Username()
	cfg.Passwd, _ = url.User.Password()
	cfg.DBName = strings.TrimPrefix(url.Path, "/")
	return cfg, nil
}

// EnsureTempDB will drop/create new temporary db with suffix in db name
// and return config with temporary db name together with cleanup func
// which will close and drop temporary db.
//
// Suffix will be sanitized to contain only allowed symbols and joined with
// cfg.DBName using "_" as separator.
//
// Default value for suffix is caller's package import path.
func EnsureTempDB(log mysql.Logger, suffix string, cfg *mysql.Config) (tempDBCfg *mysql.Config, cleanup func(), err error) {
	if suffix == "" {
		pc, _, _, _ := runtime.Caller(1)
		suffix = runtime.FuncForPC(pc).Name()
		suffix = suffix[:strings.LastIndex(suffix, ".")]
	}

	cfg = cfg.Clone()
	prefix := cfg.DBName
	cfg.DBName = ""
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, nil, err
	}
	closeDB := func() {
		err := db.Close()
		if err != nil {
			log.Print("failed to close db: ", err)
		}
	}
	defer func() {
		if err != nil {
			closeDB()
		}
	}()

	err = db.PingContext(context.Background())
	if err != nil {
		return nil, nil, err
	}

	cfg.DBName = dbName(prefix, reIdentUnsafe.ReplaceAllString(suffix, "_"))
	sqlDropDB := fmt.Sprintf("DROP DATABASE %s", quoteIdent(cfg.DBName))
	sqlCreateDB := fmt.Sprintf("CREATE DATABASE %s", quoteIdent(cfg.DBName))
	if cfg.Collation != "" {
		sqlCreateDB = fmt.Sprintf("%s COLLATE %s", sqlCreateDB, cfg.Collation)
	}
	_, err = db.ExecContext(context.Background(), sqlDropDB)
	if err != nil {
		err2 := new(mysql.MySQLError)
		if !errors.As(err, &err2) || err2.Number != 1008 {
			return nil, nil, fmt.Errorf("failed to drop temporary db: %w", err)
		}
	}
	_, err = db.ExecContext(context.Background(), sqlCreateDB)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create temporary db: %w", err)
	}

	cleanup = func() {
		_, errCleanup := db.ExecContext(context.Background(), sqlDropDB)
		if errCleanup != nil {
			log.Print("failed to drop temporary db: ", errCleanup)
		}
		closeDB()
	}
	return cfg, cleanup, nil
}

// quoteIdent returns s as a backtick-quoted MySQL identifier.
// Backticks inside an identifier are escaped by doubling them,
// see https://dev.mysql.com/doc/refman/8.4/en/identifiers.html.
func quoteIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

func dbName(prefix, suffix string) string {
	const maxDBNameLen = 63 // https://dev.mysql.com/doc/refman/5.7/en/identifier-length.html
	if len(prefix) > maxDBNameLen/2 {
		prefix = prefix[:maxDBNameLen/2]
	}
	pos := max(len(prefix)+1+len(suffix)-maxDBNameLen, 0)
	suffix = suffix[pos:]
	return fmt.Sprintf("%s_%s", prefix, suffix)
}
