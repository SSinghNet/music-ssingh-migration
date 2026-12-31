package legacy

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"
)

//go:embed sql/albums.sql
var albumsSQL string

//go:embed sql/artists.sql
var artistsSQL string

//go:embed sql/tags.sql
var tagsSQL string

type Album struct {
	ID          int64
	Name        string
	ReleaseDate sql.NullTime
	Score       sql.NullInt64
	ReviewHTML  sql.NullString
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Artists     []string
	Tags        []string
}

func Open(dsn string) (*sql.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || (cfg.Net != "tcp" && cfg.Net != "unix") {
		return nil, errors.New("MYSQL_DSN is not valid, expected user:password@tcp(host:port)/database")
	}
	cfg.Logger = &mysql.NopLogger{}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["time_zone"] = "'+00:00'"
	if err := cfg.Apply(mysql.Charset("utf8mb4", "")); err != nil {
		return nil, errors.New("MYSQL_DSN has unusable connection settings")
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, errors.New("MYSQL_DSN has unusable connection settings")
	}
	return sql.OpenDB(connector), nil
}

func withoutServerMessage(err error) error {
	if mysqlErr, ok := errors.AsType[*mysql.MySQLError](err); ok {
		return fmt.Errorf("MySQL error %d", mysqlErr.Number)
	}
	return err
}

func withoutDSN(err error) error {
	if _, ok := errors.AsType[*mysql.MySQLError](err); ok {
		return withoutServerMessage(err)
	}
	if errno, ok := errors.AsType[syscall.Errno](err); ok {
		return errno
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return errors.New("timed out")
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return errors.New("host or port not found")
	}
	if errors.Is(err, mysql.ErrNoTLS) {
		return errors.New("server does not support TLS")
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("canceled")
	}
	return errors.New("no usable connection, check MYSQL_DSN")
}

func ReadAlbums(ctx context.Context, db *sql.DB) ([]Album, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("connect to MySQL: %w", withoutDSN(err))
	}
	defer tx.Rollback()

	albums, err := readAlbumRows(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("read albums: %w", withoutServerMessage(err))
	}
	artists, err := readNames(ctx, tx, artistsSQL)
	if err != nil {
		return nil, fmt.Errorf("read artists: %w", withoutServerMessage(err))
	}
	tags, err := readNames(ctx, tx, tagsSQL)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", withoutServerMessage(err))
	}
	for i := range albums {
		albums[i].Artists = artists[albums[i].ID]
		albums[i].Tags = tags[albums[i].ID]
	}
	return albums, nil
}

func readAlbumRows(ctx context.Context, tx *sql.Tx) ([]Album, error) {
	rows, err := tx.QueryContext(ctx, albumsSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var albums []Album
	for rows.Next() {
		var a Album
		if err := rows.Scan(&a.ID, &a.Name, &a.ReleaseDate, &a.Score, &a.ReviewHTML, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		albums = append(albums, a)
	}
	return albums, rows.Err()
}

func readNames(ctx context.Context, tx *sql.Tx, query string) (map[int64][]string, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := map[int64][]string{}
	for rows.Next() {
		var albumID int64
		var name string
		if err := rows.Scan(&albumID, &name); err != nil {
			return nil, err
		}
		names[albumID] = append(names[albumID], name)
	}
	return names, rows.Err()
}
