package queue

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestRedisSlots verifies that global and user limits release only the matching epoch.
func TestRedisSlots(t *testing.T) {
	url := os.Getenv("REDIS_URL")
	if url == "" {
		t.Skip("REDIS_URL required")
	}
	ctx := context.Background()
	slots, err := NewSlots(ctx, url, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer slots.Close()
	first := "test-slots-" + time.Now().Format("150405.000000000")
	defer slots.Release(ctx, first, 1, first)
	accepted, err := slots.Acquire(ctx, first, 1, first)
	if err != nil || !accepted {
		t.Fatalf("first acquire: %v %v", accepted, err)
	}
	accepted, err = slots.Acquire(ctx, first+"-second", 1, first)
	if err != nil || accepted {
		t.Fatalf("user limit bypassed: %v %v", accepted, err)
	}
	if err = slots.Release(ctx, first, 0, first); err != nil {
		t.Fatal(err)
	}
	accepted, err = slots.Acquire(ctx, first+"-second", 1, first)
	if err != nil || accepted {
		t.Fatalf("old epoch released current slot: %v %v", accepted, err)
	}
	if err = slots.Release(ctx, first, 1, first); err != nil {
		t.Fatal(err)
	}
	accepted, err = slots.Acquire(ctx, first+"-second", 1, first)
	if err != nil || !accepted {
		t.Fatalf("slot not reusable: %v %v", accepted, err)
	}
	defer slots.Release(ctx, first+"-second", 1, first)
}

// TestRocketMQRoundTrip verifies that a broker delivers the fenced dispatch notice.
func TestRocketMQRoundTrip(t *testing.T) {
	nameserver := os.Getenv("ROCKETMQ_NAMESRV")
	if nameserver == "" {
		t.Skip("ROCKETMQ_NAMESRV required")
	}
	topic := "forklane_test_" + time.Now().Format("150405")
	broker, err := NewBroker(nameserver, topic)
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	if err = broker.StartProducer(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = broker.Send(ctx, "topic-bootstrap", 0); err != nil {
		t.Fatal(err)
	}
	received := make(chan DispatchNotice, 1)
	if err = broker.StartConsumer(nameserver, func(_ context.Context, notice DispatchNotice) error {
		if notice.JobID == "job-test" {
			select {
			case received <- notice:
			default:
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = broker.Send(ctx, "job-test", 7); err != nil {
		t.Fatal(err)
	}
	select {
	case notice := <-received:
		if notice.JobID != "job-test" || notice.Epoch != 7 {
			t.Fatalf("notice: %+v", notice)
		}
	case <-ctx.Done():
		t.Fatal("RocketMQ notice was not consumed")
	}
}
