# Egg compatibility

What remora reads from Pterodactyl and Pelican eggs, and what it does not do yet.
Source of truth is the code (`egg/`, `daemon/servers_api.go`,
`pkg/containers/docker/factory.go`); tests in `egg/compat_test.go` and
`TestProcessConfigFromEgg` run against unmodified exports in `egg/testdata/`
(sources and licenses in `egg/testdata/README.md`). The Wings API is out of scope here.

## Formats

| `meta.version` | Read |
|---|---|
| `PTDL_v1`, `PTDL_v2` | yes (JSON). v1 image falls back from `images` to `image`, like the panel. |
| `PLCN_v1`, `PLCN_v2`, `PLCN_v3` | yes (JSON). v3 may have several `startup_commands`. |
| Pelican YAML export | no |
| anything else / missing | rejected with an error |

Input is capped at 8 MiB.

## Fields

| Egg field | Status |
|---|---|
| `name`, `author`, `uuid`, `description`, `tags` | read (`uuid` only in Pelican) |
| `docker_images` | read in order; first is the default, choose with `egg_image` |
| `startup`, `startup_commands` | read; choose with `egg_startup`; `{{VAR}}` filled in by the environment factory (unknown placeholders stay as they are) |
| `variables` | read; defaults applied, overrides validated, unknown names rejected |
| `config.stop` | used as the stop command |
| `config.startup.done` | read, not used yet (no "server is up" detection) |
| `scripts.installation` (script, container, entrypoint) | read and returned by `Resolve` as `Install`; **not run**. A server config with an install script is refused. |
| `file_denylist`, `features`, `config.logs` | read, not applied |
| `config.files` | read, **not applied**: remora does not edit `server.properties`, `velocity.toml` etc. Values like `{{server.allocations.default.port}}` are therefore never filled in. |

## Variable rules

Enforced: `required`, `nullable`, `string`, `integer`, `numeric`, `boolean`, `min`, `max`, `in`, `regex`
(Go RE2; patterns it cannot compile are skipped). Every other Laravel rule is ignored.
String-form rules are split on `|`, so a regex containing `|` in that form is cut up (same as Pterodactyl).

## Known limitations seen in the fixtures

- Paper, Ketting and Velocity all rely on `config.files` and an install script, so a server created from them
  gets a start command and environment but not a working setup: no jar download, no config edits.
- Velocity has `USER_AGENT` as required without a default; create requests must set it.
- Pelican `features` such as `eula`, `java_version`, `pid_limit` are read but have no effect.
