package spark

import (
	"context"
	"testing"
	"time"
)

type fakeSender struct {
	calls  int
	onSend func()
}

func (f *fakeSender) SendMessage(context.Context, string, int64, string, bool) (bool, error) {
	f.calls++
	if f.onSend != nil {
		f.onSend()
	}
	return true, nil
}

func TestServiceSendsOnProcessStartWhenEnabled(t *testing.T) {
	store := openTestStore(t)
	target := testTarget()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := store.SyncTargets(ctx, []TargetConfig{target}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordInbound(ctx, inboundMessage(time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC), "message-1")); err != nil {
		t.Fatal(err)
	}

	sender := &fakeSender{}
	startupAt := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	service, err := NewService(store, sender, Config{
		CheckInterval: time.Hour,
		SendOnStart:   true,
		DailyAt:       8 * time.Hour,
		Location:      time.UTC,
		MaxRetries:    0,
		RetryBackoff:  time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return startupAt }
	service.SetCheckListener(func(CheckResult) { cancel() })
	if err := service.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if sender.calls != 1 {
		t.Fatalf("expected one startup delivery, got %d", sender.calls)
	}
	if due, err := store.ListDue(context.Background(), startupAt, 10); err != nil {
		t.Fatal(err)
	} else if len(due) != 0 {
		t.Fatalf("successful startup delivery should not remain due: %+v", due)
	}
}

func TestServiceRunsDueDeliveryAndPersistsSuccess(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	target := testTarget()
	if err := store.SyncTargets(ctx, []TargetConfig{target}); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	if _, err := store.RecordInbound(ctx, inboundMessage(when, "message-1")); err != nil {
		t.Fatal(err)
	}

	sender := &fakeSender{}
	config := Config{
		CheckInterval: time.Minute,
		DailyAt:       8 * time.Hour,
		Location:      time.UTC,
		MaxRetries:    0,
		RetryBackoff:  time.Minute,
		Targets:       []TargetConfig{target},
	}
	service, err := NewService(store, sender, config)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC) }
	results, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sender.calls != 1 || len(results) != 1 || !results[0].Success {
		t.Fatalf("unexpected delivery result: calls=%d results=%+v", sender.calls, results)
	}
	if due, err := store.ListDue(ctx, time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC), 10); err != nil {
		t.Fatal(err)
	} else if len(due) != 0 {
		t.Fatalf("successful target should not be immediately due: %+v", due)
	}
}

func TestServiceRepliesToNewMessageWhenEnabled(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	target := testTarget()
	if err := store.SyncTargets(ctx, []TargetConfig{target}); err != nil {
		t.Fatal(err)
	}

	sender := &fakeSender{}
	service, err := NewService(store, sender, Config{
		CheckInterval:  time.Minute,
		ReplyOnMessage: true,
		DailyAt:        8 * time.Hour,
		Location:       time.UTC,
		MaxRetries:     0,
		RetryBackoff:   time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	receivedAt := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return receivedAt }
	var delivery DeliveryResult
	service.SetDeliveryListener(func(result DeliveryResult) { delivery = result })

	message := inboundMessage(receivedAt, "message-reply")
	recorded, err := service.HandleMessage(ctx, message)
	if err != nil || !recorded {
		t.Fatalf("record target message: recorded=%v err=%v", recorded, err)
	}
	if err := service.ReplyToMessage(ctx, message); err != nil {
		t.Fatal(err)
	}
	if sender.calls != 1 {
		t.Fatalf("expected one immediate reply, got %d", sender.calls)
	}
	if delivery.Trigger != "message" || !delivery.Success {
		t.Fatalf("unexpected immediate reply result: %+v", delivery)
	}
}

func TestServiceDoesNotPostponeDailyDeliveryAfterInboundMessage(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	target := testTarget()
	if err := store.SyncTargets(ctx, []TargetConfig{target}); err != nil {
		t.Fatal(err)
	}

	day := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	if _, err := store.RecordInbound(ctx, inboundMessage(day.Add(7*time.Hour), "message-1")); err != nil {
		t.Fatal(err)
	}

	sender := &fakeSender{}
	config := Config{
		CheckInterval: time.Minute,
		DailyAt:       8 * time.Hour,
		Location:      time.UTC,
		MaxRetries:    0,
		RetryBackoff:  time.Minute,
		Targets:       []TargetConfig{target},
	}
	service, err := NewService(store, sender, config)
	if err != nil {
		t.Fatal(err)
	}
	now := day.Add(7 * time.Hour)
	service.now = func() time.Time { return now }
	if _, err := service.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if sender.calls != 0 {
		t.Fatalf("daily delivery should wait for 08:00, got %d calls", sender.calls)
	}

	if _, err := store.RecordInbound(ctx, inboundMessage(day.Add(9*time.Hour), "message-2")); err != nil {
		t.Fatal(err)
	}
	now = day.Add(9 * time.Hour)
	results, err := service.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sender.calls != 1 || len(results) != 1 || !results[0].Success {
		t.Fatalf("inbound message postponed the daily delivery: calls=%d results=%+v", sender.calls, results)
	}
}
