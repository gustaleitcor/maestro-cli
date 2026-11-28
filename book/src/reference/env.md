# Environment variables

## orq

| Variable | Default | Meaning |
| --- | --- | --- |
| `MODE` | empty | `dev` serves swagger to anyone and allows session cookies over plain http. Otherwise only someone signed in on the Maestro page sees swagger. |
| `MAESTRO_ORQ_ADDR` | `:8081` | Where orq listens. The compose file uses `:3005`. |
| `MAESTRO_ORQ_DB` | `maestro-orq.db` | The SQLite database |
| `DB_BACKUP_DIR` | empty | Where orq writes a copy of the database every day, as `maestro-orq-<date>.db`. When empty, orq makes no copies. See [Backing up the database](../admin/retention.md#backing-up-the-database). |
| `ALLOWED_ORIGINS` | required | The origins of the Maestro page, separated by commas, for CORS |
| `VIEW_URL` | The first of `ALLOWED_ORIGINS` | Where the Maestro page is served. Sign-ins return there. |
| `PODMAN_SOCKET` | `unix:///run/podman/podman.sock` | orq's own Podman, which builds images |
| `ALLOWED_FORGE_HOSTS` | `github.com,codeberg.org,gitlab.com` | The only hosts orq clones from. The list keeps anyone from pointing orq at a host on its own network. |
| `DATA_DIR` | `/maestro/data` | Where the logs and outputs of runs are kept |
| `USER_DATA_MAX_GB` | `0` | What all of a user's runs may keep, in GB. A user at the limit can't start a run until they delete one. `0` means no limit. |
| `REDIS_URL` | required | `redis://[:password@]host:port/db` of a Redis, Valkey or KeyDB |
| `COOKIE_SECURE` | `true`, or `false` with `MODE=dev` | Set it to `false` only when you serve over plain http. |
| `OIDC_ISSUER` | required | The issuer URL. It must serve `/.well-known/openid-configuration`. |
| `OIDC_CLIENT_ID` | required | |
| `OIDC_CLIENT_SECRET` | required | |
| `OIDC_REDIRECT_URL` | required | `<orq>/api/auth/callback`, as registered with the provider |
| `OIDC_SCOPES` | `openid email profile` | Separated by spaces |
| `OIDC_ROLES_CLAIM` | `roles` | The ID token claim that holds the user's roles, as a string or a list |
| `OIDC_ALLOWED_ROLES` | empty | Separated by commas. When empty, anyone the provider authenticates can sign in. |
| `OIDC_ADMIN_ROLES` | `ADMIN` | The roles that make a user an administrator, separated by commas |
| `ADMIN_EMAILS` | empty | Emails of users who are administrators whatever their roles, separated by commas |
| `MACHINE_SECRET` | empty | Encrypts the stored SSH keys. At least 32 characters. While it is empty, machines are turned off. |
| `MACHINE_PROXY_COMMANDS` | `false` | Allows machines reached through a proxy command, which runs on the orq server |

### Variables that give a setting its first value

These were limits of their own before Admin › Settings had them. Each one
that is set gives its setting a first value the first time orq starts with
it. From then on the setting is what an administrator saves on the page,
and the variable no longer counts. A setting whose variable was never set
starts at its default. [Choosing the policies](../admin/policies.md) lists
the settings.

| Variable | Setting | As |
| --- | --- | --- |
| `RUN_MAX_HOURS` | `run_max_hours` | hours |
| `RUN_PIDS` | `run_pids` | processes |
| `RUN_OUTPUT_MAX_MB` | `run_output_max_mb` | MB |
| `BUILD_TIMEOUT` | `build_timeout_minutes` | a duration, such as `45m` |
| `BUILDS_AT_ONCE` | `builds_at_once` | builds |
| `SESSION_TTL` | `session_ttl_hours` | a duration, such as `12h` |
| `KEY_TTL` | `key_ttl_days` | a duration, such as `2160h` |
| `DB_BACKUPS_KEPT` | `db_backups_kept` | copies |

[Deploying Maestro](../admin/deploy.md) and
[The identity provider](../admin/identity.md) say which of these a new
deployment has to set.

## The Maestro page, at build time

| Variable | Default | Meaning |
| --- | --- | --- |
| `VITE_ORQ_URL` | `http://localhost:8081` | Where orq is |
| `VITE_IDP_NAME` | empty | The label of the sign-in button |

## The CLI

| Variable | Meaning |
| --- | --- |
| `MAESTRO_ORQ_URL` | The Maestro server to use in place of the one the CLI kept. `--server` wins over it. |
| `MAESTRO_DOCS_URL` | Where `maestro docs` opens this book, in place of the copy inside the CLI |
| `NO_COLOR` | Prints without colours, as `--no-color` does |

## Inside each container

orq sets these after the run's own `env`.
[Inside the container](../repo/container.md#what-maestro-tells-the-program)
shows how a program uses them.

| Variable | Value |
| --- | --- |
| `MAESTRO_RUN` | The run's number |
| `MAESTRO_LINE` | The line's number in the run, starting at 1 |
| `MAESTRO_CPUS` | The line's `cpus` |
| `MAESTRO_MEMORY` | The line's `memory`, in MB |
| `MAESTRO_TIME` | The seconds the line may run, from its `timeout` or the server's limit. `0` means no limit. |
| `MAESTRO_OUTPUTS` | The line's `outputs`, one path on each text line |
