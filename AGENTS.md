# music-ssingh-migration

One-time Go tool that reads the old music.ssingh.net MySQL database and publishes one message per album to Kafka.

- `cmd/migrate`: flags, environment, summary and the end-to-end tests
- `internal/legacy`: reads MySQL. All SQL is in its `sql` folder
- `internal/markdown`: converts review HTML to Markdown
- `internal/events`: the message, the topic and the producer
- `internal/mysqltest`: MySQL with the old Sequelize schema, for tests only

The specification is `docs/legacy-migration.md` in the parent `music-platform` repo.

## Commands

```sh
go run ./cmd/migrate
go build ./...
go vet ./...
go test -race ./...
```

`go run ./cmd/migrate` is a dry run and needs `MYSQL_DSN`. Never add `-publish` against production unless the owner says so.

Tests are offline and need no Docker. They use an in-memory MySQL engine and a fake Kafka. To run them against a real MySQL server, which they start in a temporary folder, set `MYSQLD` to the path of a `mysqld` binary.

`go-mysql-server` stays at v0.20.0 because later versions need a newer Go than 1.26.

## Contracts

The topic name, message key and JSON field names are visible to Kafka consumers. Do not change them unless the task asks for it.

Only read from MySQL. Never print the DSN or review text, including in errors.

## Comments and decisions

- Write no comments in code. This includes doc comments, TODOs and commented-out code. The only exceptions are functional directives such as `//go:build` and generated markers such as `// indirect` in `go.mod`.
- Use names and tests to make code clear. Check Go code with `grep -rnE '(^|[[:space:]])//|/\*' --include='*.go' .`, which should print nothing but directives.
- Record why a decision was made in `docs/adr/NNNN-title.md`, with Status, Context, Decision and Consequences. Write one only for a real decision.
- Never invent a reason. If the reason is not in the code, history or an ADR, ask.
- Read the relevant ADRs before changing behaviour they cover.
