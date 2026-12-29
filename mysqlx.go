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
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
)

var (
	errURLPrefix   = errors.New("it must begin with mysql://")
	errURLFragment = errors.New("# must be percent-encoded")
	errURLUnclear  = errors.New("invalid host, port or params, or special characters in user, password, dbname or params are not percent-encoded")
	errURLEncoding = errors.New("special characters in user, password and params must be percent-encoded")
	errPort        = errors.New("port must be a number from 1 to 65535")
)

var (
	reIdentUnsafe = regexp.MustCompile(`[^0-9a-zA-Z$_]`)
	// An @ after the host is either part of the path or a param,
	// or the end of a password which contains an unencoded slash or question mark,
	// so it is unclear which part of the URL is wrong.
	reURLUnclear = regexp.MustCompile(`(?s)//[^/?]*[/?].*@`)
	// Parts of a URL which may contain a password: userinfo and params.
	reURLSecrets = regexp.MustCompile(`(?s)(//)[^/?]*@|[?].*`)
)

// ParseURL parses a URL like mysql://user:pass@host:port/dbname?param=value.
//
// It supports the same params as [mysql.ParseDSN].
// User, password and database name must be percent-encoded, as usual in a URL.
//
// The returned error does not include user and password.
func ParseURL(rawURL string) (*mysql.Config, error) {
	if !strings.HasPrefix(rawURL, "mysql://") {
		return nil, fmt.Errorf("failed to parse URL: %w", errURLPrefix)
	}
	url, err := parseSecretURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}
	err = validatePort(url.Port())
	if err != nil {
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}

	_, err = urlpkg.QueryUnescape(url.RawQuery)
	if err != nil {
		// Do not wrap err: it may contain part of the password.
		return nil, fmt.Errorf("failed to parse URL: %w", errURLEncoding)
	}
	// ParseDSN looks for the last slash to find params.
	params := strings.ReplaceAll(url.RawQuery, "/", "%2F")
	addr := strings.TrimSuffix(url.Host, ":") // ParseDSN does not add default port after a colon.
	cfg, err := mysql.ParseDSN("tcp(" + addr + ")/?" + params)
	if err != nil {
		if reURLUnclear.MatchString(rawURL) {
			// Do not wrap err: it may contain the end of the password as a value of a param.
			err = errURLUnclear
		}
		return nil, fmt.Errorf("failed to parse URL: %w", err)
	}
	// ParseDSN does not percent-decode user and password.
	cfg.User = url.User.Username()
	cfg.Passwd, _ = url.User.Password()
	cfg.DBName = strings.TrimPrefix(url.Path, "/")
	return cfg, nil
}

// parseSecretURL is like [urlpkg.Parse], but its error does not contain the password.
//
// The original error contains the URL, and even its cause may contain part of the password
// (e.g. the password "a/b" results in `invalid port ":a" after host`),
// so the returned error is the one for the same URL
// without the parts which may contain a password.
//
// It does not accept a fragment, because this is actually the rest of a password
// or another value which contains an unencoded hash.
func parseSecretURL(rawURL string) (*urlpkg.URL, error) {
	if strings.Contains(rawURL, "#") {
		return nil, errURLFragment
	}
	url, err := urlpkg.Parse(rawURL)
	if err == nil {
		return url, nil
	}
	if reURLUnclear.MatchString(rawURL) {
		return nil, errURLUnclear
	}
	_, err = urlpkg.Parse(reURLSecrets.ReplaceAllString(rawURL, "$1"))
	if err == nil {
		return nil, errURLEncoding
	}
	return nil, err
}

// validatePort does not include port in the error, because it may be part of the password:
// mysql://u:123456/pass@h/db is a valid URL with port 123456.
func validatePort(port string) error {
	if port == "" {
		return nil
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return errPort
	}
	return nil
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
