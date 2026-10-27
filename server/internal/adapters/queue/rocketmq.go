package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

type DispatchNotice struct {
	JobID string `json:"jobId"`
	Epoch int64  `json:"epoch"`
}

type Broker struct {
	producer rocketmq.Producer
	consumer rocketmq.PushConsumer
	topic    string
}

// NewBroker prepares RocketMQ clients without sending or consuming messages yet.
func NewBroker(nameservers, topic string) (*Broker, error) {
	addresses := []string{}
	for _, address := range strings.Split(nameservers, ";") {
		if address = strings.TrimSpace(address); address != "" {
			addresses = append(addresses, address)
		}
	}
	if len(addresses) == 0 || topic == "" {
		return nil, fmt.Errorf("RocketMQ nameserver and topic are required")
	}
	p, err := rocketmq.NewProducer(producer.WithNameServer(primitive.NamesrvAddr(addresses)), producer.WithGroupName("forklane-dispatch"), producer.WithRetry(2))
	if err != nil {
		return nil, err
	}
	return &Broker{producer: p, topic: topic}, nil
}

// StartProducer connects the dispatch publisher to RocketMQ.
func (b *Broker) StartProducer() error { return b.producer.Start() }

// Close stops the RocketMQ clients started by this adapter.
func (b *Broker) Close() {
	if b.consumer != nil {
		_ = b.consumer.Shutdown()
	}
	if b.producer != nil {
		_ = b.producer.Shutdown()
	}
}

// Send publishes only the durable job identity and fencing epoch.
func (b *Broker) Send(ctx context.Context, id string, epoch int64) error {
	body, err := json.Marshal(DispatchNotice{JobID: id, Epoch: epoch})
	if err != nil {
		return err
	}
	result, err := b.producer.SendSync(ctx, &primitive.Message{Topic: b.topic, Body: body})
	if err != nil {
		return err
	}
	if result == nil || result.Status != primitive.SendOK {
		return fmt.Errorf("RocketMQ did not confirm dispatch")
	}
	return nil
}

// StartConsumer subscribes to dispatch notices and retries transient handler failures.
func (b *Broker) StartConsumer(nameservers string, handle func(context.Context, DispatchNotice) error) error {
	addresses := primitive.NamesrvAddr(strings.Split(nameservers, ";"))
	c, err := rocketmq.NewPushConsumer(consumer.WithNameServer(addresses), consumer.WithConsumerModel(consumer.Clustering), consumer.WithGroupName("forklane-workers"))
	if err != nil {
		return err
	}
	if err = c.Subscribe(b.topic, consumer.MessageSelector{}, func(ctx context.Context, messages ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
		for _, message := range messages {
			var notice DispatchNotice
			if err := json.Unmarshal(message.Body, &notice); err != nil || notice.JobID == "" {
				continue
			}
			if err := handle(ctx, notice); err != nil {
				return consumer.ConsumeRetryLater, err
			}
		}
		return consumer.ConsumeSuccess, nil
	}); err != nil {
		return err
	}
	if err = c.Start(); err != nil {
		return err
	}
	b.consumer = c
	return nil
}
