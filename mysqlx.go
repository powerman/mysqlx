// Package mysqlx provide helpers for use with Go MySQL driver github.com/go-sql-driver/mysql.
package mysqlx

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	urlpkg "net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/powerman/reflectx"
)

const (
	defaultConnectTimeout = 3 * time.Second
	maxBMP                = 0xFFFF // The last rune of the Basic Multilingual Plane.
)

var (
	errURLPrefix   = errors.New("it must begin with mysql://")
	errURLFragment = errors.New("# must be percent-encoded")
	errURLUnclear  = errors.New("invalid host, port or params, or special characters in user, password, dbname or params are not percent-encoded")
	errURLEncoding = errors.New("special characters in user, password and params must be percent-encoded")
	errPort        = errors.New("port must be a number from 1 to 65535")
)

var (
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

// EnsureTempDB will drop/create new temporary db (e.g. for a test)
// and return copy of cfg with DBName of this db together with cleanup func which will drop it.
//
// DBName of temporary db consists of cfg.DBName, a hash,
// import path of the caller's package and suffix.
// If it is too long for MySQL then it will be shortened,
// but the hash keeps different names different.
// Recommended value for suffix is your function/test name.
//
// Time to connect is limited by cfg.Timeout and deadline of ctx,
// or by 3 seconds if neither of them is set.
//
// Cleanup func ignores cancellation of ctx.
func EnsureTempDB(ctx context.Context, suffix string, cfg *mysql.Config) (tempDBCfg *mysql.Config, cleanup func() error, err error) {
	cfg = cfg.Clone()
	prefix := cfg.DBName
	cfg.DBName = ""
	db, err := openDB(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, db.Close())
		}
	}()

	cfg.DBName = tempDBName(prefix, reflectx.CallerPkgPath(1)+"."+suffix)
	sqlDropDB := fmt.Sprintf("DROP DATABASE %s", quoteIdent(cfg.DBName))
	sqlCreateDB := fmt.Sprintf("CREATE DATABASE %s", quoteIdent(cfg.DBName))
	if cfg.Collation != "" {
		sqlCreateDB = fmt.Sprintf("%s COLLATE %s", sqlCreateDB, cfg.Collation)
	}
	_, err = db.ExecContext(ctx, sqlDropDB)
	if err != nil {
		err2 := new(mysql.MySQLError)
		if !errors.As(err, &err2) || err2.Number != 1008 {
			return nil, nil, fmt.Errorf("failed to drop temporary db: %w", err)
		}
	}
	_, err = db.ExecContext(ctx, sqlCreateDB)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create temporary db: %w", err)
	}

	cleanup = func() error {
		_, err := db.ExecContext(context.WithoutCancel(ctx), sqlDropDB)
		if err != nil {
			err = fmt.Errorf("failed to drop temporary db: %w", err)
		}
		return errors.Join(err, db.Close())
	}
	return cfg, cleanup, nil
}

// openDB returns opened and available db.
func openDB(ctx context.Context, cfg *mysql.Config) (*sql.DB, error) {
	// Driver uses cfg.Timeout only to dial, but not while waiting for a reply of the server.
	timeout := cfg.Timeout
	_, ok := ctx.Deadline()
	if timeout == 0 && !ok {
		timeout = defaultConnectTimeout
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return nil, err
	}
	err = db.PingContext(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("failed to connect to %s: %w", cfg.Addr, err), db.Close())
	}
	return db, nil
}

// quoteIdent returns s as a backtick-quoted MySQL identifier.
// Backticks inside an identifier are escaped by doubling them,
// see https://dev.mysql.com/doc/refman/8.4/en/identifiers.html.
func quoteIdent(s string) string {
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

// tempDBName returns dbName, a hash of the whole name and suffix joined by "_".
// The hash keeps names different even if the rest of them becomes the same:
// the beginning of suffix is cut if the result is too long,
// and symbols not supported by MySQL are dropped.
func tempDBName(dbName, suffix string) string {
	// The limit is in characters, but it is simpler to count bytes, and the hash makes it safe.
	const maxLen = 64 // https://dev.mysql.com/doc/refman/8.4/en/identifier-length.html
	const hashLen = 12
	sum := sha256.Sum256([]byte(dbName + "_" + suffix))
	hash := hex.EncodeToString(sum[:])[:hashLen]
	dbName = dbName[:min(len(dbName), maxLen-len("__")-hashLen)]
	tailLen := min(len(suffix), maxLen-len("__")-hashLen-len(dbName))
	name := dbName + "_" + hash + "_" + suffix[len(suffix)-tailLen:]
	return strings.Map(func(r rune) rune {
		// A rune may be cut in the middle.
		// MySQL silently replaces runes outside of the BMP by "?".
		if r == utf8.RuneError || r > maxBMP {
			return -1
		}
		return r
	}, name)
}
