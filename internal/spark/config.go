package spark

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config controls the automatic spark-renewal worker. The Douyin account
// configuration is loaded separately so this package does not own credentials.
type Config struct {
	DatabasePath   string
	CheckInterval  time.Duration
	DefaultMessage string
	SendOnStart    bool
	ReplyOnMessage bool
	DailyAt        time.Duration
	Timezone       string
	Location       *time.Location
	MaxRetries     int
	RetryBackoff   time.Duration
	Targets        []TargetConfig
}

type TargetConfig struct {
	UserID              string
	Enabled             bool
	Message             string
	ConversationID      string
	ConversationShortID int64
	IsGroup             bool
}

// DailySchedule describes the local wall-clock time at which a target should
// be sent each day. Persisted timestamps remain UTC; Location is used only
// when calculating the next natural-day boundary.
type DailySchedule struct {
	At       time.Duration
	Location *time.Location
}

func (s DailySchedule) location() *time.Location {
	if s.Location == nil {
		return time.UTC
	}
	return s.Location
}

func (s DailySchedule) scheduledAt(value time.Time) time.Time {
	location := s.location()
	local := value.In(location)
	hour := int(s.At / time.Hour)
	minute := int((s.At % time.Hour) / time.Minute)
	return time.Date(local.Year(), local.Month(), local.Day(), hour, minute, 0, 0, location)
}

// InitialDueAt schedules a new target for today's slot, or immediately when
// today's slot has already passed. The immediate case catches up a target
// when the process starts late or learns the conversation after the slot.
func (s DailySchedule) InitialDueAt(now time.Time) time.Time {
	scheduled := s.scheduledAt(now)
	if now.Before(scheduled) {
		return scheduled.UTC()
	}
	return now.UTC()
}

// NextDueAt returns the configured slot on the next local calendar day. A
// successful catch-up before today's slot must not cause a second send later
// on the same natural day.
func (s DailySchedule) NextDueAt(now time.Time) time.Time {
	return s.scheduledAt(now).AddDate(0, 0, 1).UTC()
}

// NextDueAtAfterMessage keeps today's scheduled delivery when an immediate
// reply happens before the daily slot; otherwise it advances to tomorrow.
func (s DailySchedule) NextDueAtAfterMessage(now time.Time) time.Time {
	scheduled := s.scheduledAt(now)
	if now.Before(scheduled) {
		return scheduled.UTC()
	}
	return scheduled.AddDate(0, 0, 1).UTC()
}

type fileConfig struct {
	Spark fileSparkConfig `json:"spark" yaml:"spark"`
}

type fileSparkConfig struct {
	DatabasePath   string             `json:"state_db" yaml:"state_db"`
	CheckInterval  string             `json:"check_interval" yaml:"check_interval"`
	DefaultMessage string             `json:"default_message" yaml:"default_message"`
	SendOnStart    bool               `json:"send_on_start" yaml:"send_on_start"`
	ReplyOnMessage bool               `json:"reply_on_message" yaml:"reply_on_message"`
	DailyAt        string             `json:"daily_at" yaml:"daily_at"`
	Timezone       string             `json:"timezone" yaml:"timezone"`
	MaxRetries     int                `json:"max_retries" yaml:"max_retries"`
	RetryBackoff   string             `json:"retry_backoff" yaml:"retry_backoff"`
	Targets        []fileTargetConfig `json:"targets" yaml:"targets"`
}

type fileTargetConfig struct {
	UserID              string `json:"user_id" yaml:"user_id"`
	Enabled             *bool  `json:"enabled" yaml:"enabled"`
	Message             string `json:"message" yaml:"message"`
	ConversationID      string `json:"conversation_id" yaml:"conversation_id"`
	ConversationShortID int64  `json:"conversation_short_id" yaml:"conversation_short_id"`
	IsGroup             bool   `json:"is_group" yaml:"is_group"`
}

// LoadConfig reads the spark section from the same JSON/YAML file used for
// the Douyin SDK configuration.
func LoadConfig(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Config{}, fmt.Errorf("spark config path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read spark config %s: %w", path, err)
	}
	raw := fileConfig{Spark: fileSparkConfig{
		DatabasePath:  "data/spark.db",
		CheckInterval: "1m",
		DailyAt:       "08:00",
		Timezone:      "Asia/Shanghai",
		MaxRetries:    3,
		RetryBackoff:  "30s",
	}}
	if extension := strings.ToLower(filepath.Ext(path)); extension == ".yaml" || extension == ".yml" {
		err = yaml.Unmarshal(data, &raw)
	} else {
		err = json.Unmarshal(data, &raw)
	}
	if err != nil {
		return Config{}, fmt.Errorf("decode spark config %s: %w", path, err)
	}
	return raw.Spark.runtime()
}

func (raw fileSparkConfig) runtime() (Config, error) {
	if strings.TrimSpace(raw.DatabasePath) == "" {
		raw.DatabasePath = "data/spark.db"
	}
	checkInterval, err := parseDuration("check_interval", raw.CheckInterval, false)
	if err != nil {
		return Config{}, err
	}
	dailyAt, err := parseClock("daily_at", raw.DailyAt)
	if err != nil {
		return Config{}, err
	}
	timezone := strings.TrimSpace(raw.Timezone)
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return Config{}, fmt.Errorf("timezone %q: %w", timezone, err)
	}
	retryBackoff, err := parseDuration("retry_backoff", raw.RetryBackoff, false)
	if err != nil {
		return Config{}, err
	}
	if raw.MaxRetries < 0 {
		return Config{}, fmt.Errorf("max_retries cannot be negative")
	}
	if len(raw.Targets) == 0 {
		return Config{}, fmt.Errorf("spark.targets must contain at least one target")
	}

	config := Config{
		DatabasePath:   raw.DatabasePath,
		CheckInterval:  checkInterval,
		DefaultMessage: strings.TrimSpace(raw.DefaultMessage),
		SendOnStart:    raw.SendOnStart,
		ReplyOnMessage: raw.ReplyOnMessage,
		DailyAt:        dailyAt,
		Timezone:       timezone,
		Location:       location,
		MaxRetries:     raw.MaxRetries,
		RetryBackoff:   retryBackoff,
		Targets:        make([]TargetConfig, 0, len(raw.Targets)),
	}
	seen := make(map[string]struct{}, len(raw.Targets))
	for index, target := range raw.Targets {
		userID := strings.TrimSpace(target.UserID)
		if userID == "" {
			return Config{}, fmt.Errorf("spark.targets[%d].user_id is required", index)
		}
		if _, exists := seen[userID]; exists {
			return Config{}, fmt.Errorf("spark.targets contains duplicate user_id %q", userID)
		}
		seen[userID] = struct{}{}

		enabled := true
		if target.Enabled != nil {
			enabled = *target.Enabled
		}
		message := strings.TrimSpace(target.Message)
		if message == "" {
			message = config.DefaultMessage
		}
		if enabled && message == "" {
			return Config{}, fmt.Errorf("spark.targets[%d] needs message or spark.default_message", index)
		}
		if (strings.TrimSpace(target.ConversationID) == "") != (target.ConversationShortID == 0) {
			return Config{}, fmt.Errorf("spark.targets[%d] must provide both conversation_id and conversation_short_id", index)
		}
		config.Targets = append(config.Targets, TargetConfig{
			UserID:              userID,
			Enabled:             enabled,
			Message:             message,
			ConversationID:      strings.TrimSpace(target.ConversationID),
			ConversationShortID: target.ConversationShortID,
			IsGroup:             target.IsGroup,
		})
	}
	return config, nil
}

func parseClock(name, value string) (time.Duration, error) {
	parsed, err := time.Parse("15:04", strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("%s must use 24-hour HH:MM format: %w", name, err)
	}
	return time.Duration(parsed.Hour())*time.Hour + time.Duration(parsed.Minute())*time.Minute, nil
}

func parseDuration(name, value string, allowZero bool) (time.Duration, error) {
	result, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("%s must be a duration such as 30s or 24h: %w", name, err)
	}
	if allowZero {
		if result < 0 {
			return 0, fmt.Errorf("%s cannot be negative", name)
		}
	} else if result <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", name)
	}
	return result, nil
}
