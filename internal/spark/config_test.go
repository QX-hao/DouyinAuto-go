package spark

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadConfigParsesTargetDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `
session_id: ignored-by-spark
spark:
  state_db: data/test.db
  check_interval: 30s
  default_message: "续一下"
  send_on_start: true
  reply_on_message: true
  daily_at: "08:00"
  timezone: Asia/Shanghai
  max_retries: 2
  retry_backoff: 10s
  targets:
    - user_id: "66944359022"
      conversation_id: "0:1:66944359022:1591691015363006"
      conversation_short_id: 7151410098219270663
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	config, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.CheckInterval != 30*time.Second || config.MaxRetries != 2 {
		t.Fatalf("unexpected global config: %+v", config)
	}
	if config.DailyAt != 8*time.Hour || config.Timezone != "Asia/Shanghai" {
		t.Fatalf("unexpected daily schedule: %+v", config)
	}
	if !config.SendOnStart {
		t.Fatal("expected send_on_start to be enabled")
	}
	if !config.ReplyOnMessage {
		t.Fatal("expected reply_on_message to be enabled")
	}
	if len(config.Targets) != 1 {
		t.Fatalf("expected one target, got %d", len(config.Targets))
	}
	target := config.Targets[0]
	if target.UserID != "66944359022" || !target.Enabled {
		t.Fatalf("unexpected target identity: %+v", target)
	}
	if target.Message != "续一下" {
		t.Fatalf("unexpected target defaults: %+v", target)
	}
}

func TestLoadConfigRejectsMissingMessageForEnabledTarget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `
spark:
  daily_at: "08:00"
  timezone: Asia/Shanghai
  targets:
    - user_id: "66944359022"
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("expected missing message error")
	}
}

func TestDailyScheduleUsesNaturalDays(t *testing.T) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	schedule := DailySchedule{At: 8 * time.Hour, Location: location}

	before := time.Date(2026, 11, 30, 7, 30, 0, 0, location)
	if got, want := schedule.InitialDueAt(before), time.Date(2026, 11, 30, 8, 0, 0, 0, location).UTC(); !got.Equal(want) {
		t.Fatalf("initial due before daily slot: got %s want %s", got, want)
	}

	late := time.Date(2026, 11, 30, 9, 0, 0, 0, location)
	if got, want := schedule.InitialDueAt(late), late.UTC(); !got.Equal(want) {
		t.Fatalf("late initial due should catch up immediately: got %s want %s", got, want)
	}
	if got, want := schedule.NextDueAt(time.Date(2026, 11, 30, 7, 0, 0, 0, location)), time.Date(2026, 12, 1, 8, 0, 0, 0, location).UTC(); !got.Equal(want) {
		t.Fatalf("next due after early catch-up: got %s want %s", got, want)
	}
}
