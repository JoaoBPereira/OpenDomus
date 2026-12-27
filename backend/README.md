# OpenDomus backend (Go)

The server: it polls the devices, stores every reading in PostgreSQL, runs the automations
and serves the REST API used by `../frontend` and `../backoffice`, plus an MCP server at `/mcp`.

## Features

- Device polling for Shelly (1, EM, Plug S, Plus/Gen3 Plug S, Plug M Gen3), NOUS A1T, SNZB-02D (MQTT),
  Starlight ST1820 thermostat, EcoForest, Rohan Air (Tuya) and Renault (MyRenault).
- Tags with float, boolean and location values and full history (TimescaleDB).
- Automations as a node graph: timer, sunrise/sunset and tag-value triggers; and/or/condition/
  delayed-check gates; device, HTTP and WhatsApp actions. Timers with a date (`at`) instead of a cron run once, and the
  automation deletes itself after the last one.
- JWT login, `admin` user created from `ADMIN_PASSWORD`, API-key endpoints for sensors and phones
  (`/saveTagValue`, `/location`; the key goes in the `X-API-Key` header or at the end of the URL).
- Weather from IPMA, daily maintenance job, WhatsApp alerts via callmebot.
- MCP tools for AI assistants (only when `MCP_AUTH_TOKEN` is set): `list_devices`, `list_tags`, `get_tag_latest_value`,
  `get_tag_history`, `get_tag_history_between_dates`.

## Commands

```sh
go run ./cmd/od              # dev, from this folder (reads ../.env)
go run ./cmd/od --debug      # keep tag values in memory only (no tag value writes)
go build -o od ./cmd/od     # single binary
```

Docker, from the repository root: `docker build -f Dockerfile.go -t opendomus-app:latest .` builds the same image
layout as `Dockerfile` (nginx + both frontends + the backend on port 4000).

Required variables: `JWT_SECRET`, `DB_HOST`, `DB_NAME`, `DB_USER` (see `../.env.example`). `ADMIN_PASSWORD`
is read once, to create the `admin` user when it does not exist.

## Layout

```
cmd/od/            main.go (config, database, signals), app.go (wires the managers and servers)
internal/
  config/           Config, loaded once from the environment
  postgres/         connection pool (QueryInto, Exec, InTx) and the schema migrations
  logger/           slog handler: console, daily od-*.log file, public.log table
  httpclient/       shared http.Client (timeouts come from the context)
  parse/            loosely typed values (numbers as strings, dates) into Go values
  schedule/         cron jobs (robfig/cron, 5 or 6 fields)
  models/           plain data: Tag, TagValue*, DeviceFields, Automation, pagination
  devices/          one type per device: Shelly*, NousA1T, EcoForest, RohanAir (Tuya), SNZB02D (MQTT), ST1820, Renault
  renault/          MyRenault API client
  managers/         TagsManager, DevicesManager, UsersManager, AutomationsManager, TasksManager, WeatherIPMAManager
  rest/             http.Server and the middlewares; rest/routes holds the handlers (Handlers struct) and the JWT Auth
  mcp/              MCP server mounted at /mcp
```

Dependencies are passed in constructors: `main` builds the config, the database and the managers,
and hands each package what it needs. The devices see the TagsManager through the small
`devices.TagStore` interface. Every database call takes a `context.Context` (the request context in
the handlers, a bounded one in the jobs) and errors are returned to the caller; the handlers map
`managers.ErrNotFound` to 404, `managers.ErrInvalid` to 400 (with its text) and everything else to 500
(the cause only goes to the log).

Logging is `log/slog` with structured fields: `slog.Info("tags loaded", "count", n)`. The handler in
`internal/logger` writes each record to the console, to a daily rotating file (kept 14 days) and to
the `public.log` table.

The REST routes are registered in lowercase too, for the clients written when Express matched any case.

## API rules

- Lists are JSON arrays, `[]` when empty. `latestTagValueFloat` and `latestTagValueLocation` answer `null` for a
  tag that never had a value; `nearestTagValueFloat` answers 404.
- Ranges take `timestampBegin` and `timestampEnd`. Dates are ISO 8601. A range of more than 100000 values is a 400.
  `tagValueFloatRange` with `changesOnly=true` leaves out the values that repeat the one before (the last is always there).
- `saveTagValue` answers the text `true`, or 400 / 404 / 500 with `{ "message": ... }`. The optional `timestamp` is a date
  or Unix seconds or milliseconds, from 1970 to at most 5 minutes in the future. `location` uses the time of arrival
  instead of a timestamp it cannot use.
- Saving devices, tags and automations and `POST /restart` need the admin role, except the automations that only set the
  target of a thermostat on some dates, which the dashboard saves for any user. An edited device or tag is in use at once.
- `PUT /devices/:id` and `PUT /tags/:id` write every column, so they need the same fields as the `POST`.
- Values older than the `expiresIn` days of their tag are deleted at 01:00, locations too; 0 keeps them forever.

## Notes from the port

This is a port of the original Node/TypeScript backend, which is no longer in the repository.

### Differences from the TypeScript version

Fixed on purpose:

- `GET /nearestTagValueFloat` works (the TypeScript SQL was rejected by PostgreSQL, so it always answered `0`).
- The startup database check tested `rowCount > 1`, which always tried to `CREATE DATABASE`.
- `POST /restart` keeps the `--debug` flag and restarts only the managers; the HTTP server keeps running.
- Invalid timestamps and non-numeric values in `POST /saveTagValue` are rejected instead of storing `NaN` or failing later.
- `GET /devices`, `POST /devices` and `PUT /devices/:id` return the rows of the device table; they no
  longer build live devices (each call used to start a new polling job that was never stopped).
- A database error while loading the tags stops the startup instead of running with no tags.
- `GET /powerConsumption` looks up the device type of the tag again, so the `NOUS A1T` counter rule
  applies (the port had left it as a TODO).
- The `users.role` column and the admin role are a schema migration (v2) instead of running on every start.

Kept on purpose, to behave the same:

- Optional fields missing from `POST/PUT /devices` and `/tags` are stored as empty strings / 0.

Other notes:

- **Rohan Air (Tuya)**: `devices/tuya.go` is a port of the `tuyapi` 3.3 protocol and was not tested against
  the real device yet. It discovers the device IP by UDP; putting the IP in the device `url` skips the discovery.
- **Log files** rotate daily and are deleted after 14 days; the 20 MB cap and gzip of winston are not implemented.
- Jobs run in goroutines, so the latest value of a `Tag`, the tag list of `TagsManager` and the device list of
  `DevicesManager` are protected by mutexes: use `tag.GetLatestValue()` / `tag.SetLatestValue()`.
- Every query has a 30 second timeout (`postgres.QueryTimeout`).
