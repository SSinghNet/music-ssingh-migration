# music-ssingh-migration

One-time tool that reads the retired music.ssingh.net MySQL database and publishes one Kafka message per album to `legacy-albums`, for `music-central` to import.

The message and its rules are specified in [legacy-migration.md](https://github.com/SSinghNet/music-platform/blob/main/docs/legacy-migration.md).

## Run

| Variable | Notes |
| --- | --- |
| `MYSQL_DSN` | `user:password@tcp(host:3306)/database`. An account with only `SELECT` is enough |
| `KAFKA_BROKERS` | Comma-separated `host:port`. Needed only with `-publish` |

Without flags it is a dry run. It reads and converts every album, prints a summary and never connects to Kafka:

```sh
go run ./cmd/migrate
```

```
albums: 5
with a score: 2
with a review but no score: 1
without artists: 1
distinct tags: 2
dry run, nothing published; use -publish to publish
```

To publish:

```sh
go run ./cmd/migrate -publish
```

Any failure exits with status 1. An album that cannot be converted, such as one with a score over 100, stops the run before anything is published. If publishing itself fails, some albums may already be in the topic. Run it again: the keys and content are the same, and consumers ignore an album they already have.

## What to know about the data

- All SQL is in `internal/legacy/sql`. It runs in one read-only, repeatable-read transaction, so all tables are read from the same moment.
- Dates are read as UTC, which is what Sequelize writes by default. Time zone, `parseTime` and charset settings in the DSN are overridden.
- Artists and tags are in the order they were linked. The old database stores whole seconds, so links made in the same second are ordered by artist or tag ID.
- Reviews become CommonMark. Line breaks in the HTML source collapse to spaces, as in a browser. Underline and strikethrough have no CommonMark form, so only their text is kept.
