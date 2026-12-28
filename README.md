# Helpers for use with Go MySQL driver github.com/go-sql-driver/mysql

[![License MIT](https://img.shields.io/badge/license-MIT-royalblue.svg)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/powerman/mysqlx?color=blue)](https://go.dev/)
[![Test](https://img.shields.io/github/actions/workflow/status/powerman/mysqlx/test.yml?label=test)](https://github.com/powerman/mysqlx/actions/workflows/test.yml)
[![Coverage Status](https://raw.githubusercontent.com/powerman/mysqlx/gh-badges/coverage.svg)](https://github.com/powerman/mysqlx/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/powerman/mysqlx?color=blue)](https://github.com/powerman/mysqlx/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/powerman/mysqlx.svg)](https://pkg.go.dev/github.com/powerman/mysqlx)

![Linux | amd64 arm64 armv7 ppc64le s390x riscv64](https://img.shields.io/badge/Linux-amd64%20arm64%20armv7%20ppc64le%20s390x%20riscv64-royalblue)
![macOS | amd64 arm64](https://img.shields.io/badge/macOS-amd64%20arm64-royalblue)
![Windows | amd64 arm64](https://img.shields.io/badge/Windows-amd64%20arm64-royalblue)

## Test

Integration tests are skipped unless `MYSQLX_TEST_MYSQL_URL` is set to the URL of a MySQL server
whose user is allowed to create and drop databases
with names starting with the database name from this URL.

To run them with MySQL from `docker-compose.yml`,
create `mise.local.toml` with any free port:

```toml
[env]
_mysqlx_mysql_addr_port = '13306'
MYSQLX_TEST_MYSQL_URL = 'mysql://{{env._mysqlx_mysql_auth_login}}:{{env._mysqlx_mysql_auth_pass}}@127.0.0.1:{{env._mysqlx_mysql_addr_port}}/{{env._mysqlx_mysql_db_name}}'
```

and start MySQL:

```bash
mise x -- docker compose up -d
```
