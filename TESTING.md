# Testing

Integration tests are skipped unless `MYSQLX_TEST_MYSQL_URL` is set to the URL of a MySQL server
whose user is allowed to create and drop databases
with names starting with the database name from this URL.

To run them with MySQL from `docker-compose.yml`:

1. Install [mise](https://mise.jdx.dev/getting-started.html).
2. Add `mise.local.toml` to your global git ignore (by default it is `~/.config/git/ignore`),
   because this file contains only your own settings.
3. Create `mise.local.toml` with any free port:

   ```toml
   [env]
   _mysqlx_mysql_addr_port = '13306'
   MYSQLX_TEST_MYSQL_URL = 'mysql://{{env._mysqlx_mysql_auth_login}}:{{env._mysqlx_mysql_auth_pass}}@127.0.0.1:{{env._mysqlx_mysql_addr_port}}/{{env._mysqlx_mysql_db_name}}'
   ```

4. Start MySQL:

   ```bash
   mise x -- docker compose up -d
   ```
