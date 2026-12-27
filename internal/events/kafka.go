package events

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

const TopicLegacyAlbums = "legacy-albums"

type Kafka struct {
	client *kgo.Client
}

func NewKafka(brokers []string, opts ...kgo.Opt) (*Kafka, error) {
	client, err := kgo.NewClient(append([]kgo.Opt{
		kgo.SeedBrokers(brokers...),
		kgo.RequiredAcks(kgo.AllISRAcks()),
		kgo.AllowAutoTopicCreation(),
		kgo.DialTimeout(2 * time.Second),
		kgo.UnknownTopicRetries(-1),
		kgo.RecordDeliveryTimeout(30 * time.Second),
		kgo.AllowIdempotentProduceCancellation(),
	}, opts...)...)
	if err != nil {
		return nil, err
	}
	return &Kafka{client: client}, nil
}

func (k *Kafka) Close() { k.client.Close() }

func (k *Kafka) PublishAlbums(ctx context.Context, albums []Album) (int, error) {
	records := make([]*kgo.Record, len(albums))
	for i, a := range albums {
		value, err := json.Marshal(a)
		if err != nil {
			return 0, fmt.Errorf("marshal album %d: %w", a.LegacyID, err)
		}
		records[i] = &kgo.Record{
			Topic: TopicLegacyAlbums,
			Key:   strconv.AppendInt(nil, a.LegacyID, 10),
			Value: value,
		}
	}
	results := k.client.ProduceSync(ctx, records...)
	published := 0
	for _, r := range results {
		if r.Err == nil {
			published++
		}
	}
	return published, results.FirstErr()
}
