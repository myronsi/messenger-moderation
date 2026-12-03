package channels

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myronsi/messenger-moderation/internal/audit"
	"github.com/myronsi/messenger-moderation/internal/content"
	"github.com/myronsi/messenger-moderation/internal/messenger"
	"github.com/myronsi/messenger-moderation/internal/staff"
)

const (
	MaxReasonText = 1000
	MaxTags       = 5
)

var (
	ErrInvalid     = errors.New("invalid request")
	ErrNotFound    = errors.New("not found")
	ErrUnavailable = errors.New("messenger is not connected")
	Actions        = []string{
		"remove_public_name", "unlock_public_name", "suspend", "unsuspend", "mark_sensitive", "unmark_sensitive", "remove_topics",
	}
)

type Messenger interface {
	Channel(ctx context.Context, chatID int64) (messenger.ChannelView, error)
	ActOnChannel(ctx context.Context, chatID int64, req messenger.ChannelActionRequest) (messenger.ChannelChange, error)
	TagBlocklist(ctx context.Context) ([]messenger.BlockedTag, error)
	BlockTag(ctx context.Context, tag, staffRef string) (string, int64, error)
	UnblockTag(ctx context.Context, tag string) (bool, error)
}

type Service struct {
	mod *pgxpool.Pool
	m   Messenger
	log *slog.Logger
}

func NewService(mod *pgxpool.Pool, m Messenger, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{mod: mod, m: m, log: log}
}

type ActionRequest struct {
	Action     string   `json:"action"`
	ReasonCode string   `json:"reason_code"`
	ReasonText string   `json:"reason_text"`
	Category   bool     `json:"category"`
	Tags       []string `json:"tags"`
}

type BlockResult struct {
	Tag                 string `json:"tag"`
	RemovedFromChannels int64  `json:"removed_from_channels"`
}

func staffRef(st staff.Staff) string { return "staff:" + strconv.FormatInt(st.ID, 10) }

func target(id int64) string { return strconv.FormatInt(id, 10) }

func (s *Service) Get(ctx context.Context, st staff.Staff, chatID int64) (messenger.ChannelView, error) {
	if s.m == nil {
		return messenger.ChannelView{}, ErrUnavailable
	}
	v, err := s.m.Channel(ctx, chatID)
	if err != nil {
		return messenger.ChannelView{}, messengerError(err)
	}
	if err := audit.Write(ctx, s.mod, audit.Entry{StaffID: &st.ID, Action: "channel.viewed", TargetType: "chat", TargetID: target(chatID)}); err != nil {
		return messenger.ChannelView{}, fmt.Errorf("data access log: %w", err)
	}
	return v, nil
}

func (s *Service) Act(ctx context.Context, st staff.Staff, chatID int64, r ActionRequest) (messenger.ChannelChange, error) {
	if !slices.Contains(Actions, r.Action) {
		return messenger.ChannelChange{}, fmt.Errorf("%w: unknown action", ErrInvalid)
	}
	if !slices.Contains(content.ReasonCodes, r.ReasonCode) {
		return messenger.ChannelChange{}, fmt.Errorf("%w: choose a rule from the guidelines", ErrInvalid)
	}
	text, err := cleanText(r.ReasonText, MaxReasonText, "the note")
	if err != nil {
		return messenger.ChannelChange{}, err
	}
	req := messenger.ChannelActionRequest{Action: r.Action, ReasonCode: r.ReasonCode, ReasonText: text, StaffRef: staffRef(st)}
	if r.Action == "remove_topics" {
		if !r.Category && len(r.Tags) == 0 {
			return messenger.ChannelChange{}, fmt.Errorf("%w: choose the category, tags or both", ErrInvalid)
		}
		if len(r.Tags) > MaxTags {
			return messenger.ChannelChange{}, fmt.Errorf("%w: at most %d tags", ErrInvalid, MaxTags)
		}
		req.Category, req.Tags = r.Category, r.Tags
	}
	if s.m == nil {
		return messenger.ChannelChange{}, ErrUnavailable
	}
	res, err := s.m.ActOnChannel(ctx, chatID, req)
	if err != nil {
		return messenger.ChannelChange{}, messengerError(err)
	}
	details := map[string]any{
		"chat_id": target(chatID), "reason_code": r.ReasonCode, "reason_text": text, "changed": res.Changed, "after": res.Channel,
	}
	if r.Action == "remove_topics" {
		details["category"], details["tags"] = r.Category, r.Tags
	}
	if err := audit.Write(ctx, s.mod, audit.Entry{StaffID: &st.ID, Action: "channel." + r.Action, TargetType: "chat", TargetID: target(chatID), Details: details}); err != nil {
		s.log.ErrorContext(ctx, "channel action done in Messenger but not recorded", "staff_id", st.ID, "chat_id", chatID, "action", r.Action, "error", err)
		return res, fmt.Errorf("the action was done but could not be recorded: %w", err)
	}
	return res, nil
}

func (s *Service) Tags(ctx context.Context) ([]messenger.BlockedTag, error) {
	if s.m == nil {
		return nil, ErrUnavailable
	}
	list, err := s.m.TagBlocklist(ctx)
	if err != nil {
		return nil, messengerError(err)
	}
	if list == nil {
		list = []messenger.BlockedTag{}
	}
	return list, nil
}

func (s *Service) Block(ctx context.Context, st staff.Staff, tag string) (BlockResult, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" || utf8.RuneCountInString(tag) > 64 {
		return BlockResult{}, fmt.Errorf("%w: a tag is 1 to 24 letters or digits", ErrInvalid)
	}
	if s.m == nil {
		return BlockResult{}, ErrUnavailable
	}
	cleaned, removed, err := s.m.BlockTag(ctx, tag, staffRef(st))
	if err != nil {
		return BlockResult{}, messengerError(err)
	}
	if err := audit.Write(ctx, s.mod, audit.Entry{StaffID: &st.ID, Action: "channel_tag.blocked", TargetType: "channel_tag", TargetID: cleaned,
		Details: map[string]any{"removed_from_channels": removed}}); err != nil {
		s.log.ErrorContext(ctx, "tag blocked in Messenger but not recorded", "staff_id", st.ID, "tag", cleaned, "error", err)
		return BlockResult{}, fmt.Errorf("the tag was blocked but this could not be recorded: %w", err)
	}
	return BlockResult{Tag: cleaned, RemovedFromChannels: removed}, nil
}

func (s *Service) Unblock(ctx context.Context, st staff.Staff, tag string) (bool, error) {
	if s.m == nil {
		return false, ErrUnavailable
	}
	removed, err := s.m.UnblockTag(ctx, tag)
	if err != nil {
		return false, messengerError(err)
	}
	if err := audit.Write(ctx, s.mod, audit.Entry{StaffID: &st.ID, Action: "channel_tag.unblocked", TargetType: "channel_tag", TargetID: tag,
		Details: map[string]any{"removed": removed}}); err != nil {
		s.log.ErrorContext(ctx, "tag unblocked in Messenger but not recorded", "staff_id", st.ID, "tag", tag, "error", err)
		return removed, fmt.Errorf("the tag was allowed again but this could not be recorded: %w", err)
	}
	return removed, nil
}

func cleanText(t string, limit int, what string) (string, error) {
	t = strings.TrimSpace(t)
	if utf8.RuneCountInString(t) > limit {
		return "", fmt.Errorf("%w: %s is at most %d characters", ErrInvalid, what, limit)
	}
	if strings.IndexFunc(t, func(c rune) bool { return unicode.IsControl(c) && c != '\n' }) >= 0 {
		return "", fmt.Errorf("%w: %s has control characters", ErrInvalid, what)
	}
	return t, nil
}

func messengerError(err error) error {
	var field *messenger.FieldError
	switch {
	case errors.As(err, &field):
		return fmt.Errorf("%w: %s", ErrInvalid, field.Error())
	case errors.Is(err, messenger.ErrNotFound):
		return fmt.Errorf("%w: no channel with this ID in Messenger", ErrNotFound)
	case errors.Is(err, messenger.ErrNotConfigured):
		return ErrUnavailable
	}
	return err
}
