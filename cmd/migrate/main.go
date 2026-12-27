package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/SSinghNet/music-ssingh-migration/internal/events"
	"github.com/SSinghNet/music-ssingh-migration/internal/legacy"

	"github.com/twmb/franz-go/pkg/kgo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx, os.Args[1:], os.Getenv, os.Stdout)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "migration failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, out io.Writer, opts ...kgo.Opt) error {
	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	publish := flags.Bool("publish", false, "publish to Kafka instead of only printing a summary")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	dsn := getenv("MYSQL_DSN")
	if dsn == "" {
		return errors.New("MYSQL_DSN is not set")
	}
	brokers := splitBrokers(getenv("KAFKA_BROKERS"))
	if *publish && len(brokers) == 0 {
		return errors.New("KAFKA_BROKERS is not set, and -publish needs it")
	}

	albums, err := loadAlbums(ctx, dsn)
	if err != nil {
		return err
	}
	fmt.Fprint(out, summarize(albums))
	if !*publish {
		fmt.Fprintln(out, "dry run, nothing published; use -publish to publish")
		return nil
	}

	kafka, err := events.NewKafka(brokers, opts...)
	if err != nil {
		return fmt.Errorf("set up Kafka: %w", err)
	}
	defer kafka.Close()
	published, err := kafka.PublishAlbums(ctx, albums)
	if err != nil {
		return fmt.Errorf("published %d of %d albums, safe to run again: %w", published, len(albums), err)
	}
	fmt.Fprintf(out, "published %d albums to %s\n", published, events.TopicLegacyAlbums)
	return nil
}

func splitBrokers(list string) []string {
	var brokers []string
	for b := range strings.SplitSeq(list, ",") {
		if b = strings.TrimSpace(b); b != "" {
			brokers = append(brokers, b)
		}
	}
	return brokers
}

func loadAlbums(ctx context.Context, dsn string) ([]events.Album, error) {
	db, err := legacy.Open(dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := legacy.ReadAlbums(ctx, db)
	if err != nil {
		return nil, err
	}
	albums := make([]events.Album, 0, len(rows))
	var problems []error
	for _, row := range rows {
		a, err := events.NewAlbum(row)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		albums = append(albums, a)
	}
	return albums, errors.Join(problems...)
}
