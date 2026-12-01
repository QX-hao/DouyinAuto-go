package spark

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"douyin-auto-go/douyin"
)

type MessageSender interface {
	SendMessage(context.Context, string, int64, string, bool) (bool, error)
}

type DeliveryResult struct {
	TargetUserID string
	Success      bool
	Attempt      int
	Trigger      string
	ScheduledAt  time.Time
	SentAt       time.Time
	NextDueAt    time.Time
	Err          error
}

type DeliveryListener func(DeliveryResult)
type CheckResult struct {
	Trigger    string
	CheckedAt  time.Time
	DueTargets int
	Delivered  int
}

type CheckListener func(CheckResult)

type Service struct {
	store          *Store
	sender         MessageSender
	config         Config
	schedule       DailySchedule
	now            func() time.Time
	deliveryListen DeliveryListener
	checkListen    CheckListener
}

func NewService(store *Store, sender MessageSender, config Config) (*Service, error) {
	if store == nil {
		return nil, errors.New("spark store is required")
	}
	if sender == nil {
		return nil, errors.New("spark message sender is required")
	}
	return &Service{
		store:    store,
		sender:   sender,
		config:   config,
		schedule: DailySchedule{At: config.DailyAt, Location: config.Location},
		now:      func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *Service) SetDeliveryListener(listener DeliveryListener) {
	s.deliveryListen = listener
}

func (s *Service) SetCheckListener(listener CheckListener) {
	s.checkListen = listener
}

// HandleMessage records only messages whose sender is present in the
// configured target list. The message content is intentionally not persisted.
func (s *Service) HandleMessage(ctx context.Context, message douyin.Message) (bool, error) {
	return s.store.RecordInbound(ctx, message)
}

// ReplyToMessage schedules and sends an immediate reply for a newly recorded
// target message when reply_on_message is enabled. Duplicate inbound messages
// must be filtered by HandleMessage before this method is called.
func (s *Service) ReplyToMessage(ctx context.Context, message douyin.Message) error {
	if !s.config.ReplyOnMessage || message.SenderID == 0 {
		return nil
	}
	now := s.now()
	scheduled, err := s.store.ScheduleMessageReply(ctx, strconv.FormatInt(message.SenderID, 10), now)
	if err != nil {
		return err
	}
	if !scheduled {
		s.emitCheckResult(CheckResult{Trigger: "message", CheckedAt: now})
		return nil
	}
	results, err := s.runOnce(ctx, "message")
	s.emitDeliveryResults(results)
	s.emitCheckResult(CheckResult{Trigger: "message", CheckedAt: now, DueTargets: len(results), Delivered: countSuccessful(results)})
	return err
}

// Run performs one immediate check and then continues until the context is
// canceled. Incoming messages update state independently through HandleMessage.
func (s *Service) Run(ctx context.Context) error {
	startupAt := s.now()
	if s.config.SendOnStart {
		if err := s.store.ScheduleStartup(ctx, startupAt); err != nil {
			return err
		}
	}
	results, err := s.runOnce(ctx, "startup")
	s.emitDeliveryResults(results)
	s.emitCheckResult(CheckResult{Trigger: "startup", CheckedAt: startupAt, DueTargets: len(results), Delivered: countSuccessful(results)})
	if err != nil {
		return err
	}
	ticker := time.NewTicker(s.config.CheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			checkedAt := s.now()
			results, err := s.runOnce(ctx, "scheduled")
			s.emitDeliveryResults(results)
			s.emitCheckResult(CheckResult{Trigger: "scheduled", CheckedAt: checkedAt, DueTargets: len(results), Delivered: countSuccessful(results)})
			if err != nil {
				return err
			}
		}
	}
}

func (s *Service) RunOnce(ctx context.Context) ([]DeliveryResult, error) {
	return s.runOnce(ctx, "scheduled")
}

func (s *Service) runOnce(ctx context.Context, trigger string) ([]DeliveryResult, error) {
	now := s.now()
	if err := s.store.InitializeDue(ctx, now, s.schedule); err != nil {
		return nil, err
	}
	targets, err := s.store.ListDue(ctx, now, 100)
	if err != nil {
		return nil, err
	}
	results := make([]DeliveryResult, 0, len(targets))
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return results, nil
		}
		result := DeliveryResult{
			TargetUserID: target.UserID,
			Attempt:      target.RetryCount + 1,
			Trigger:      trigger,
			ScheduledAt:  target.NextDueAt,
		}
		sent, sendErr := s.sender.SendMessage(
			ctx,
			target.ConversationID,
			target.ConversationShortID,
			target.Message,
			target.IsGroup,
		)
		if sendErr == nil && !sent {
			sendErr = errors.New("send message returned false")
		}
		if sendErr != nil {
			result.Err = sendErr
			failedAt := s.now()
			if err := s.markSendFailure(ctx, target, failedAt, trigger, sendErr); err != nil {
				return results, fmt.Errorf("record failed spark delivery for %s: %w", target.UserID, err)
			}
			results = append(results, result)
			continue
		}
		sentAt := s.now()
		if err := s.markSendSuccess(ctx, target, sentAt, trigger); err != nil {
			return results, fmt.Errorf("record successful spark delivery for %s: %w", target.UserID, err)
		}
		result.Success = true
		result.SentAt = sentAt
		result.NextDueAt = s.nextDueAfterDelivery(sentAt, trigger)
		results = append(results, result)
	}
	return results, nil
}

func (s *Service) markSendSuccess(ctx context.Context, target DueTarget, sentAt time.Time, trigger string) error {
	if trigger == "message" {
		return s.store.MarkMessageReplySuccess(ctx, target, sentAt, s.schedule)
	}
	return s.store.MarkSendSuccess(ctx, target, sentAt, s.schedule)
}

func (s *Service) markSendFailure(ctx context.Context, target DueTarget, failedAt time.Time, trigger string, sendErr error) error {
	if trigger == "message" {
		return s.store.MarkMessageReplyFailure(ctx, target, failedAt, s.config.MaxRetries, s.config.RetryBackoff, s.schedule, sendErr)
	}
	return s.store.MarkSendFailure(ctx, target, failedAt, s.config.MaxRetries, s.config.RetryBackoff, s.schedule, sendErr)
}

func (s *Service) nextDueAfterDelivery(sentAt time.Time, trigger string) time.Time {
	if trigger == "message" {
		return s.schedule.NextDueAtAfterMessage(sentAt)
	}
	return s.schedule.NextDueAt(sentAt)
}

func (s *Service) emitDeliveryResults(results []DeliveryResult) {
	if s.deliveryListen == nil {
		return
	}
	for _, result := range results {
		s.deliveryListen(result)
	}
}

func (s *Service) emitCheckResult(result CheckResult) {
	if s.checkListen != nil {
		s.checkListen(result)
	}
}

func countSuccessful(results []DeliveryResult) int {
	count := 0
	for _, result := range results {
		if result.Success {
			count++
		}
	}
	return count
}
