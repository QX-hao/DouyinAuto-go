package spark

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"douyin-auto-go/douyin"
)

func testTarget() TargetConfig {
	return TargetConfig{
		UserID:  "66944359022",
		Enabled: true,
		Message: "续一下",
		IsGroup: false,
	}
}

func testSchedule() DailySchedule {
	return DailySchedule{At: 8 * time.Hour, Location: time.UTC}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "spark.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func inboundMessage(at time.Time, id string) douyin.Message {
	return douyin.Message{
		MessageID:           id,
		ConversationID:      "0:1:66944359022:1591691015363006",
		ConversationShortID: 7151410098219270663,
		SenderID:            66944359022,
		SenderSecUID:        "sec-target",
		Timestamp:           at,
	}
}

func TestStoreRecordsConfiguredMessagesAndDeduplicates(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if err := store.SyncTargets(ctx, []TargetConfig{testTarget()}); err != nil {
		t.Fatal(err)
	}

	when := time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC)
	if recorded, err := store.RecordInbound(ctx, inboundMessage(when, "message-1")); err != nil || !recorded {
		t.Fatalf("record first inbound: recorded=%v err=%v", recorded, err)
	}
	if recorded, err := store.RecordInbound(ctx, inboundMessage(when, "message-1")); err != nil || recorded {
		t.Fatalf("record duplicate inbound: recorded=%v err=%v", recorded, err)
	}
	unknown := inboundMessage(when, "message-unknown")
	unknown.SenderID = 123
	if recorded, err := store.RecordInbound(ctx, unknown); err != nil || recorded {
		t.Fatalf("record unconfigured inbound: recorded=%v err=%v", recorded, err)
	}
	if err := store.InitializeDue(ctx, when, testSchedule()); err != nil {
		t.Fatal(err)
	}
	if recorded, err := store.RecordInbound(ctx, inboundMessage(when.Add(30*time.Minute), "message-2")); err != nil || !recorded {
		t.Fatalf("record second inbound: recorded=%v err=%v", recorded, err)
	}

	dueAt := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	due, err := store.ListDue(ctx, dueAt, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].ConversationShortID != 7151410098219270663 {
		t.Fatalf("unexpected due targets: %+v", due)
	}
	if err := store.MarkSendSuccess(ctx, due[0], dueAt, testSchedule()); err != nil {
		t.Fatal(err)
	}
	nextDueAt := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	if due, err = store.ListDue(ctx, nextDueAt, 10); err != nil {
		t.Fatal(err)
	} else if len(due) != 1 {
		t.Fatalf("expected target due again on the next natural day, got %+v", due)
	}
}

func TestStoreDisablesTargetsRemovedFromConfig(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	target := testTarget()
	other := target
	other.UserID = "123"
	if err := store.SyncTargets(ctx, []TargetConfig{target, other}); err != nil {
		t.Fatal(err)
	}
	if err := store.SyncTargets(ctx, []TargetConfig{target}); err != nil {
		t.Fatal(err)
	}
	message := inboundMessage(time.Now().UTC(), "removed-target-message")
	message.SenderID = 123
	if recorded, err := store.RecordInbound(ctx, message); err != nil || recorded {
		t.Fatalf("removed target should be ignored: recorded=%v err=%v", recorded, err)
	}
}

func TestStoreSchedulesKnownTargetsOnStartup(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if err := store.SyncTargets(ctx, []TargetConfig{testTarget()}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordInbound(ctx, inboundMessage(time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC), "message-1")); err != nil {
		t.Fatal(err)
	}

	beforeStartup := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	if err := store.InitializeDue(ctx, beforeStartup, testSchedule()); err != nil {
		t.Fatal(err)
	}
	due, err := store.ListDue(ctx, beforeStartup, 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("find initial due target: due=%+v err=%v", due, err)
	}
	if err := store.MarkSendSuccess(ctx, due[0], beforeStartup, testSchedule()); err != nil {
		t.Fatal(err)
	}

	startupAt := time.Date(2026, 11, 30, 18, 0, 0, 0, time.UTC)
	if err := store.ScheduleStartup(ctx, startupAt); err != nil {
		t.Fatal(err)
	}
	startupDue, err := store.ListDue(ctx, startupAt, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(startupDue) != 1 || !startupDue[0].NextDueAt.Equal(startupAt) {
		t.Fatalf("expected target due immediately on startup: %+v", startupDue)
	}
}

func TestStoreRetriesFailedDeliveryThenAdvancesCycle(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if err := store.SyncTargets(ctx, []TargetConfig{testTarget()}); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 11, 30, 7, 0, 0, 0, time.UTC)
	if _, err := store.RecordInbound(ctx, inboundMessage(when, "message-1")); err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeDue(ctx, when, testSchedule()); err != nil {
		t.Fatal(err)
	}
	dueAt := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	due, err := store.ListDue(ctx, dueAt, 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("find initial due target: due=%+v err=%v", due, err)
	}

	if err := store.MarkSendFailure(ctx, due[0], dueAt, 2, time.Minute, testSchedule(), context.DeadlineExceeded); err != nil {
		t.Fatal(err)
	}
	if retry, err := store.ListDue(ctx, dueAt.Add(30*time.Second), 10); err != nil {
		t.Fatal(err)
	} else if len(retry) != 0 {
		t.Fatalf("target should wait for retry backoff: %+v", retry)
	}
	if retry, err := store.ListDue(ctx, dueAt.Add(time.Minute), 10); err != nil {
		t.Fatal(err)
	} else if len(retry) != 1 || retry[0].RetryCount != 1 {
		t.Fatalf("expected first retry: %+v", retry)
	} else if err := store.MarkSendFailure(ctx, retry[0], dueAt.Add(time.Minute), 2, time.Minute, testSchedule(), context.DeadlineExceeded); err != nil {
		t.Fatal(err)
	} else if retry, err := store.ListDue(ctx, dueAt.Add(3*time.Minute), 10); err != nil {
		t.Fatal(err)
	} else if len(retry) != 1 || retry[0].RetryCount != 2 {
		t.Fatalf("expected second retry: %+v", retry)
	} else if err := store.MarkSendFailure(ctx, retry[0], dueAt.Add(3*time.Minute), 2, time.Minute, testSchedule(), context.DeadlineExceeded); err != nil {
		t.Fatal(err)
	} else if retry, err := store.ListDue(ctx, dueAt.Add(4*time.Minute), 10); err != nil {
		t.Fatal(err)
	} else if len(retry) != 0 {
		t.Fatalf("exhausted retries should wait for the next daily slot: %+v", retry)
	}
}
