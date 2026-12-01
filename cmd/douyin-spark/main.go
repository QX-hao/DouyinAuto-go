package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"douyin-auto-go/douyin"
	"douyin-auto-go/internal/appconfig"
	"douyin-auto-go/internal/spark"
)

func main() {
	configPath := flag.String("config", os.Getenv("DOUYIN_CONFIG"), "JSON/YAML config file containing Douyin and spark settings")
	abogusCommand := flag.String("abogus-command", os.Getenv("DOUYIN_ABOGUS_COMMAND"), "external a_bogus signer executable")
	flag.Parse()

	douyinConfig, err := appconfig.Load(*configPath)
	if err != nil {
		fatal(err)
	}
	sparkConfig, err := spark.LoadConfig(*configPath)
	if err != nil {
		fatal(err)
	}
	if *abogusCommand != "" {
		douyinConfig.ABogusGenerator = appconfig.CommandABogusGenerator(*abogusCommand)
	}

	store, err := spark.OpenStore(sparkConfig.DatabasePath)
	if err != nil {
		fatal(err)
	}
	defer store.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := store.SyncTargets(ctx, sparkConfig.Targets); err != nil {
		fatal(err)
	}
	fmt.Fprintf(os.Stdout,
		"spark scheduler configured: state_db=%s check_interval=%s daily_at=%s timezone=%s send_on_start=%t reply_on_message=%t targets=%d enabled_targets=%d\n",
		sparkConfig.DatabasePath,
		sparkConfig.CheckInterval,
		sparkConfig.DailyAt,
		sparkConfig.Timezone,
		sparkConfig.SendOnStart,
		sparkConfig.ReplyOnMessage,
		len(sparkConfig.Targets),
		countEnabledTargets(sparkConfig.Targets),
	)
	for _, target := range sparkConfig.Targets {
		fmt.Fprintf(os.Stdout,
			"spark target configured: user_id=%s enabled=%t conversation_known=%t message_configured=%t\n",
			target.UserID,
			target.Enabled,
			target.ConversationID != "" && target.ConversationShortID != 0,
			target.Message != "",
		)
	}

	sdk, err := douyin.New(douyinConfig)
	if err != nil {
		fatal(err)
	}
	defer sdk.Close()

	service, err := spark.NewService(store, sdk, sparkConfig)
	if err != nil {
		fatal(err)
	}
	service.SetDeliveryListener(func(result spark.DeliveryResult) {
		if result.Success {
			fmt.Fprintf(os.Stdout,
				"spark message sent: trigger=%s user_id=%s attempt=%d scheduled_at=%s sent_at=%s next_due_at=%s\n",
				result.Trigger,
				result.TargetUserID,
				result.Attempt,
				formatTime(result.ScheduledAt, sparkConfig.Location),
				formatTime(result.SentAt, sparkConfig.Location),
				formatTime(result.NextDueAt, sparkConfig.Location),
			)
			return
		}
		fmt.Fprintf(os.Stderr,
			"spark message failed: trigger=%s user_id=%s attempt=%d scheduled_at=%s error=%v\n",
			result.Trigger,
			result.TargetUserID,
			result.Attempt,
			formatTime(result.ScheduledAt, sparkConfig.Location),
			result.Err,
		)
	})
	service.SetCheckListener(func(result spark.CheckResult) {
		fmt.Fprintf(os.Stdout,
			"spark check: trigger=%s checked_at=%s due_targets=%d delivered=%d\n",
			result.Trigger,
			formatTime(result.CheckedAt, sparkConfig.Location),
			result.DueTargets,
			result.Delivered,
		)
	})
	sdk.SetMessageListener(func(message douyin.Message) {
		recorded, err := service.HandleMessage(ctx, message)
		if err != nil {
			fmt.Fprintln(os.Stderr, "record spark message:", err)
			return
		}
		if recorded {
			fmt.Fprintf(os.Stdout,
				"spark activity recorded: received_at=%s user_id=%d message_id=%s conversation_id=%s conversation_short_id=%d message_type=%d\n",
				formatTime(message.Timestamp, sparkConfig.Location),
				message.SenderID,
				message.MessageID,
				message.ConversationID,
				message.ConversationShortID,
				message.MessageType,
			)
			if err := service.ReplyToMessage(ctx, message); err != nil {
				fmt.Fprintf(os.Stderr, "spark message reply error: at=%s user_id=%d error=%v\n", formatTime(time.Now(), sparkConfig.Location), message.SenderID, err)
			}
		}
	})
	sdk.SetConnectionListener(func(status douyin.ConnectionStatus) {
		fmt.Fprintf(os.Stderr, "websocket status: at=%s status=%s\n", formatTime(time.Now(), sparkConfig.Location), status)
	})
	sdk.SetConnectionErrorListener(func(err error) {
		fmt.Fprintf(os.Stderr, "websocket error: at=%s error=%v\n", formatTime(time.Now(), sparkConfig.Location), err)
	})
	sdk.SetMessageErrorListener(func(err error) {
		fmt.Fprintf(os.Stderr, "message decode error: at=%s error=%v\n", formatTime(time.Now(), sparkConfig.Location), err)
	})

	if err := sdk.Connect(ctx); err != nil {
		fatal(err)
	}
	if err := service.Run(ctx); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func countEnabledTargets(targets []spark.TargetConfig) int {
	count := 0
	for _, target := range targets {
		if target.Enabled {
			count++
		}
	}
	return count
}

func formatTime(value time.Time, location *time.Location) string {
	if value.IsZero() {
		return "-"
	}
	if location != nil {
		value = value.In(location)
	}
	return value.Format(time.RFC3339)
}
