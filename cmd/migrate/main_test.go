package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SSinghNet/music-ssingh-migration/internal/events"
	"github.com/SSinghNet/music-ssingh-migration/internal/mysqltest"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
)

//go:embed testdata/seed.sql
var seed string

//go:embed testdata/messages.json
var wantMessages []byte

const wantSummary = `albums: 5
with a score: 2
with a review but no score: 1
without artists: 1
distinct tags: 2
`

type message struct {
	key   string
	value string
}

func fakeKafka(t *testing.T) (cluster *kfake.Cluster, brokers string) {
	t.Helper()
	cluster, err := kfake.NewCluster(kfake.NumBrokers(1), kfake.SeedTopics(3, events.TopicLegacyAlbums))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cluster.Close)
	return cluster, strings.Join(cluster.ListenAddrs(), ",")
}

func migrate(t *testing.T, dsn, brokers string, args []string, opts ...kgo.Opt) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	env := map[string]string{"MYSQL_DSN": dsn, "KAFKA_BROKERS": brokers}
	var out bytes.Buffer
	err := run(ctx, args, func(key string) string { return env[key] }, &out, opts...)
	return out.String(), err
}

func consume(t *testing.T, brokers string, count int) []message {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.ConsumeTopics(events.TopicLegacyAlbums),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var got []message
	for len(got) < count {
		fetches := client.PollFetches(ctx)
		if err := fetches.Err(); err != nil {
			t.Fatalf("consumed %d of %d messages: %v", len(got), count, err)
		}
		fetches.EachRecord(func(r *kgo.Record) { got = append(got, message{string(r.Key), string(r.Value)}) })
	}
	if len(got) != count {
		t.Fatalf("consumed %d messages, want %d", len(got), count)
	}
	return got
}

func decode(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPublishesEveryAlbumAndCanRunAgain(t *testing.T) {
	dsn := mysqltest.Start(t, seed)
	cluster, brokers := fakeKafka(t)
	var weakAcks, notIdempotent atomic.Int32
	cluster.ControlKey(int16(kmsg.Produce), func(req kmsg.Request) (kmsg.Response, error, bool) {
		cluster.KeepControl()
		produce := req.(*kmsg.ProduceRequest)
		if produce.Acks != -1 {
			weakAcks.Add(1)
		}
		for _, topic := range produce.Topics {
			for _, p := range topic.Partitions {
				var batch kmsg.RecordBatch
				if err := batch.ReadFrom(p.Records); err != nil || batch.ProducerID < 0 {
					notIdempotent.Add(1)
				}
			}
		}
		return nil, nil, false
	})

	want := decode(t, wantMessages).(map[string]any)
	hostile := dsn + "?parseTime=false&loc=America%2FNew_York&time_zone=%27-05%3A00%27&charset=latin1"
	for range 2 {
		out, err := migrate(t, hostile, brokers, []string{"-publish"})
		if err != nil {
			t.Fatal(err)
		}
		if want := wantSummary + "published 5 albums to legacy-albums\n"; out != want {
			t.Errorf("got output %q, want %q", out, want)
		}
	}

	values := map[string][]string{}
	for _, m := range consume(t, brokers, 2*len(want)) {
		values[m.key] = append(values[m.key], m.value)
	}
	if len(values) != len(want) {
		t.Errorf("got %d keys, want %d", len(values), len(want))
	}
	for key, wantValue := range want {
		runs := values[key]
		if len(runs) != 2 || runs[0] != runs[1] {
			t.Errorf("album %s was not published identically twice: %q", key, runs)
			continue
		}
		if got := decode(t, []byte(runs[0])); !reflect.DeepEqual(got, wantValue) {
			t.Errorf("album %s\n got %v\nwant %v", key, got, wantValue)
		}
	}
	if weakAcks.Load() != 0 || notIdempotent.Load() != 0 {
		t.Errorf("%d requests without acks from all replicas, %d batches without idempotence", weakAcks.Load(), notIdempotent.Load())
	}
}

func TestDryRunNeverContactsKafka(t *testing.T) {
	dsn := mysqltest.Start(t, seed)
	cluster, brokers := fakeKafka(t)
	var requests atomic.Int32
	cluster.Control(func(kmsg.Request) (kmsg.Response, error, bool) {
		cluster.KeepControl()
		requests.Add(1)
		return nil, nil, false
	})
	out, err := migrate(t, dsn, brokers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := wantSummary + "dry run, nothing published; use -publish to publish\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
	if n := requests.Load(); n != 0 {
		t.Errorf("Kafka received %d requests", n)
	}
	if _, err := migrate(t, dsn, "", nil); err != nil {
		t.Errorf("dry run without KAFKA_BROKERS: %v", err)
	}
}

func TestUnreachableBrokerFails(t *testing.T) {
	dsn := mysqltest.Start(t, seed)
	out, err := migrate(t, dsn, "127.0.0.1:1", []string{"-publish"}, kgo.RecordDeliveryTimeout(time.Second))
	if err == nil || !strings.Contains(err.Error(), "published 0 of 5 albums") {
		t.Errorf("got error %v", err)
	}
	if strings.Contains(out, "published") {
		t.Errorf("output claims success: %q", out)
	}
}

func TestRejectedProduceFails(t *testing.T) {
	dsn := mysqltest.Start(t, seed)
	cluster, brokers := fakeKafka(t)
	cluster.ControlKey(int16(kmsg.Produce), func(req kmsg.Request) (kmsg.Response, error, bool) {
		cluster.KeepControl()
		produce := req.(*kmsg.ProduceRequest)
		resp := produce.ResponseKind().(*kmsg.ProduceResponse)
		for _, topic := range produce.Topics {
			rt := kmsg.NewProduceResponseTopic()
			rt.Topic, rt.TopicID = topic.Topic, topic.TopicID
			for _, p := range topic.Partitions {
				rp := kmsg.NewProduceResponseTopicPartition()
				rp.Partition, rp.ErrorCode = p.Partition, kerr.TopicAuthorizationFailed.Code
				rt.Partitions = append(rt.Partitions, rp)
			}
			resp.Topics = append(resp.Topics, rt)
		}
		return resp, nil, true
	})
	_, err := migrate(t, dsn, brokers, []string{"-publish"})
	if err == nil || !strings.Contains(err.Error(), "TOPIC_AUTHORIZATION_FAILED") {
		t.Errorf("got error %v", err)
	}
}

func TestInvalidAlbumStopsBeforePublishing(t *testing.T) {
	dsn := mysqltest.Start(t, seed+"UPDATE albums SET score = 101 WHERE id IN (7, 412);\n")
	_, err := migrate(t, dsn, "127.0.0.1:1", []string{"-publish"})
	if err == nil || strings.Count(err.Error(), "score 101 is not between 0 and 100") != 2 {
		t.Errorf("got error %v", err)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	previous := os.Stderr
	os.Stderr = file
	defer func() { os.Stderr = previous }()
	fn()
	written, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(written)
}

func TestBadInvocationFailsWithoutShowingTheDSN(t *testing.T) {
	const dsn = "someuser:hunter2@tcp(127.0.0.1:1)/somedatabase"
	tests := []struct {
		name, dsn, brokers string
		args               []string
		want               string
	}{
		{"no DSN", "", "", nil, "MYSQL_DSN is not set"},
		{"malformed DSN", "someuser:hunter2@nonsense", "", nil, "MYSQL_DSN is not valid"},
		{"DSN without an at sign", "someuser:hunter2 tcp(127.0.0.1:1)/somedatabase", "", nil, "MYSQL_DSN is not valid"},
		{"DSN without a protocol", "someuser:hunter2@127.0.0.1(127.0.0.1:1)/somedatabase", "", nil, "MYSQL_DSN is not valid"},
		{"password as host", "someuser@tcp(hunter2.invalid:1)/somedatabase", "", nil, "connect to MySQL: host or port not found"},
		{"password as port", "someuser@tcp(127.0.0.1:hunter2)/somedatabase", "", nil, "connect to MySQL: host or port not found"},
		{"password as socket", "someuser@unix(/hunter2)/somedatabase", "", nil, "connect to MySQL"},
		{"unreachable MySQL", dsn, "", nil, "connect to MySQL: connection refused"},
		{"publish without brokers", dsn, " , ", []string{"-publish"}, "KAFKA_BROKERS is not set"},
		{"DSN as brokers", dsn, dsn, []string{"-publish"}, "KAFKA_BROKERS is not valid"},
		{"argument instead of flag", dsn, "", []string{"publish"}, "unexpected argument"},
		{"DSN as argument", dsn, "", []string{dsn}, "unexpected argument"},
		{"DSN as flag", dsn, "", []string{"-" + dsn}, "unexpected flag"},
		{"DSN as unknown flag", dsn, "", []string{"--dsn=" + dsn}, "unexpected flag"},
		{"DSN as flag value", dsn, "", []string{"-publish=" + dsn}, "unexpected flag"},
		{"DSN after the flag", dsn, "", []string{"-publish", dsn}, "unexpected argument"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out string
			var err error
			stderr := captureStderr(t, func() { out, err = migrate(t, tt.dsn, tt.brokers, tt.args) })
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want %q", err, tt.want)
			}
			shown := out + stderr
			if err != nil {
				shown += err.Error()
			}
			for _, part := range []string{"someuser", "hunter2", "127.0.0.1", "somedatabase"} {
				if strings.Contains(shown, part) {
					t.Errorf("%q from the DSN was shown in %q", part, shown)
				}
			}
		})
	}
}

func TestRejectedByMySQLFailsWithoutShowingTheDSN(t *testing.T) {
	dsn := mysqltest.Start(t, seed)
	for _, wrong := range []string{
		strings.TrimSuffix(dsn, "music") + "hunter2",
		dsn + "?hunter2=1",
	} {
		var out string
		var err error
		stderr := captureStderr(t, func() { out, err = migrate(t, wrong, "", nil) })
		if err == nil || !strings.Contains(err.Error(), "MySQL error ") {
			t.Errorf("got error %v", err)
			continue
		}
		if strings.Contains(out+stderr+err.Error(), "hunter2") {
			t.Errorf("part of the DSN was shown in %q", out+stderr+err.Error())
		}
	}
}

func TestCredentialsAsBrokersAreNotShown(t *testing.T) {
	dsn := mysqltest.Start(t, seed)
	_, err := migrate(t, dsn, "someuser:hunter2", []string{"-publish"})
	if err == nil || err.Error() != errInvalidBrokers.Error() {
		t.Errorf("got error %v", err)
	}
}

func TestBrokersWithoutHostAndPortAreRefusedBeforeReadingMySQL(t *testing.T) {
	for _, brokers := range []string{
		":1", "kafka.invalid", "kafka.invalid:", "kafka.invalid:port", "kafka.invalid:0", "kafka.invalid:65536", "[::1]", "::1",
		"kafka.invalid:1, :1", "kafka.invalid:1,other.invalid", "some user:1", "someuser@kafka.invalid:1",
	} {
		out, err := migrate(t, "user@tcp(127.0.0.1:1)/music", brokers, []string{"-publish"})
		if err == nil || err.Error() != errInvalidBrokers.Error() || out != "" {
			t.Errorf("%q: got output %q and error %v", brokers, out, err)
		}
	}
	for _, brokers := range []string{"kafka.invalid:1", "127.0.0.1:1, [::1]:1", "kafka.invalid:1,"} {
		_, err := migrate(t, "user@tcp(127.0.0.1:1)/music", brokers, []string{"-publish"})
		if err == nil || !strings.Contains(err.Error(), "connect to MySQL") {
			t.Errorf("%q: got error %v", brokers, err)
		}
	}
}

func TestConnectionProblemsHaveTheirOwnText(t *testing.T) {
	dsn := mysqltest.Start(t, seed)
	_, err := migrate(t, dsn+"?tls=true", "", nil)
	if err == nil || err.Error() != "connect to MySQL: server does not support TLS" {
		t.Errorf("without TLS: got error %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = run(ctx, nil, func(string) string { return dsn }, io.Discard)
	if err == nil || err.Error() != "connect to MySQL: canceled" {
		t.Errorf("canceled: got error %v", err)
	}
}

func TestHelpShowsTheFlags(t *testing.T) {
	var err error
	stderr := captureStderr(t, func() { _, err = migrate(t, "", "", []string{"-h"}) })
	if !errors.Is(err, flag.ErrHelp) || !strings.Contains(stderr, "-publish") {
		t.Errorf("got error %v and %q", err, stderr)
	}
}
