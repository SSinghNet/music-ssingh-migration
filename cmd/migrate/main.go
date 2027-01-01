package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/SSinghNet/music-ssingh-migration/internal/events"
	"github.com/SSinghNet/music-ssingh-migration/internal/legacy"

	"github.com/twmb/franz-go/pkg/kgo"
)

var errInvalidBrokers = errors.New("KAFKA_BROKERS is not valid, expected host:port, separated by commas")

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
	flags.SetOutput(io.Discard)
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		flags.SetOutput(os.Stderr)
		flags.Usage()
		return err
	} else if err != nil {
		return errors.New("unexpected flag or flag value, only -publish is accepted")
	}
	if flags.NArg() > 0 {
		return errors.New("unexpected argument, only -publish is accepted")
	}
	dsn := getenv("MYSQL_DSN")
	if dsn == "" {
		return errors.New("MYSQL_DSN is not set")
	}
	brokers := splitBrokers(getenv("KAFKA_BROKERS"))
	if *publish && len(brokers) == 0 {
		return errors.New("KAFKA_BROKERS is not set, and -publish needs it")
	}
	if *publish && slices.ContainsFunc(brokers, func(b string) bool { return !isHostAndPort(b) }) {
		return errInvalidBrokers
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
		return errInvalidBrokers
	}
	defer kafka.Close()
	published, err := kafka.PublishAlbums(ctx, albums)
	if err != nil {
		return fmt.Errorf("published %d of %d albums, safe to run again: %w", published, len(albums), err)
	}
	fmt.Fprintf(out, "published %d albums to %s\n", published, events.TopicLegacyAlbums)
	return nil
}

func isHostAndPort(broker string) bool {
	host, port, err := net.SplitHostPort(broker)
	if err != nil || host == "" || strings.ContainsAny(host, "@(/ ") {
		return false
	}
	number, err := strconv.ParseUint(port, 10, 16)
	return err == nil && number > 0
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
