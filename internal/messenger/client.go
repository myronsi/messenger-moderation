package messenger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNotConfigured = errors.New("the Messenger internal API is not configured")
	ErrNotFound      = errors.New("not found in Messenger")
	ErrForbidden     = errors.New("messenger refused the action")
	ErrNotVerified   = errors.New("the reported file is not verified")
)

type FieldError struct {
	Field   string
	Message string
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Message }

type Client struct {
	base  string
	token string
	http  *http.Client
}

func New(base, token string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{base: strings.TrimRight(base, "/"), token: token, http: hc}
}

type StatusView struct {
	Status         string     `json:"status"`
	Since          *time.Time `json:"since"`
	Restrictions   []string   `json:"restrictions"`
	CanAppeal      bool       `json:"can_appeal"`
	ProbationUntil *time.Time `json:"probation_until"`
	DecidedBy      string     `json:"decided_by"`
	ReasonCode     *string    `json:"reason_code"`
	ReasonText     *string    `json:"reason_text"`
}

type Change struct {
	Before StatusView `json:"before"`
	After  StatusView `json:"after"`
}

type Dismissal struct {
	Dismissed int        `json:"dismissed"`
	Before    StatusView `json:"before"`
	After     StatusView `json:"after"`
}

type StatusRequest struct {
	Status     string `json:"status"`
	ReasonCode string `json:"reason_code"`
	ReasonText string `json:"reason_text"`
	StaffRef   string `json:"staff_ref,omitempty"`
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

func (c *Client) SetStatus(ctx context.Context, userID int64, req StatusRequest) (Change, error) {
	var out Change
	err := c.do(ctx, http.MethodPost, "/users/"+id(userID)+"/status", req, &out)
	return out, err
}

func (c *Client) DismissReports(ctx context.Context, userID int64, reporterIDs []int64) (Dismissal, error) {
	var body any
	if reporterIDs != nil {
		ids := make([]string, len(reporterIDs))
		for i, r := range reporterIDs {
			ids[i] = id(r)
		}
		body = map[string][]string{"reporter_ids": ids}
	}
	var out Dismissal
	err := c.do(ctx, http.MethodPost, "/users/"+id(userID)+"/reports/dismiss", body, &out)
	return out, err
}

func (c *Client) SetPackHidden(ctx context.Context, kind string, packID int64, hidden bool) (bool, error) {
	action := "unhide"
	if hidden {
		action = "hide"
	}
	var out struct {
		Changed bool `json:"changed"`
	}
	err := c.do(ctx, http.MethodPost, "/packs/"+kind+"/"+id(packID)+"/"+action, nil, &out)
	return out.Changed, err
}

type Removal struct {
	ChatID         string  `json:"chat_id"`
	MessageID      string  `json:"message_id"`
	SenderID       *string `json:"sender_id"`
	ReasonCode     string  `json:"reason_code"`
	ReasonText     string  `json:"reason_text"`
	AlreadyRemoved bool    `json:"already_removed"`
}

func (c *Client) RemoveMessage(ctx context.Context, chatID, messageID int64, reasonCode, reasonText string) (Removal, error) {
	var out Removal
	body := map[string]string{"reason_code": reasonCode, "reason_text": reasonText}
	err := c.do(ctx, http.MethodPost, "/chats/"+id(chatID)+"/messages/"+id(messageID)+"/remove", body, &out)
	return out, err
}

func (c *Client) DeleteAccount(ctx context.Context, userID int64) error {
	return c.do(ctx, http.MethodDelete, "/users/"+id(userID), nil, nil)
}

func (c *Client) PackImage(ctx context.Context, attachmentID string) (*http.Response, error) {
	resp, err := c.send(ctx, http.MethodGet, "/pack-images/"+attachmentID, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer func() { _ = resp.Body.Close() }()
		return nil, failure(resp)
	}
	return resp, nil
}

type ReportFile struct {
	N            int        `json:"n"`
	AttachmentID string     `json:"attachment_id"`
	Kind         string     `json:"kind"`
	Filename     string     `json:"filename"`
	ContentType  string     `json:"content_type"`
	Size         int64      `json:"size"`
	State        string     `json:"state"`
	CheckedAt    *time.Time `json:"checked_at"`
}

func reportFiles(reportID int64) string { return "/content-reports/" + id(reportID) + "/files" }

func (c *Client) ReportFiles(ctx context.Context, reportID int64) ([]ReportFile, error) {
	var out struct {
		Files []ReportFile `json:"files"`
	}
	err := c.do(ctx, http.MethodGet, reportFiles(reportID), nil, &out)
	return out.Files, err
}

func (c *Client) ReportFile(ctx context.Context, reportID int64, n int, byteRange string) (*http.Response, error) {
	resp, err := c.stream(ctx, reportFiles(reportID)+"/"+strconv.Itoa(n), byteRange)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		return resp, nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusConflict {
		return nil, ErrNotVerified
	}
	return nil, failure(resp)
}

func (c *Client) ReleaseReportFiles(ctx context.Context, reportID int64) (int64, error) {
	var out struct {
		Released int64 `json:"released"`
	}
	err := c.do(ctx, http.MethodDelete, reportFiles(reportID), nil, &out)
	return out.Released, err
}

type Channel struct {
	ChatID           string     `json:"chat_id"`
	Name             *string    `json:"name"`
	PublicName       *string    `json:"public_name"`
	Category         *string    `json:"category"`
	Tags             []string   `json:"tags"`
	Sensitive        bool       `json:"sensitive"`
	SensitiveByStaff bool       `json:"sensitive_by_staff"`
	SuspendedAt      *time.Time `json:"suspended_at"`
	PublicNameLocked bool       `json:"public_name_locked"`
}

type ChannelAction struct {
	ID         string    `json:"id"`
	Action     string    `json:"action"`
	ReasonCode string    `json:"reason_code"`
	ReasonText string    `json:"reason_text"`
	Detail     string    `json:"detail"`
	StaffRef   *string   `json:"staff_ref"`
	CreatedAt  time.Time `json:"created_at"`
}

type ChannelView struct {
	Channel Channel         `json:"channel"`
	Actions []ChannelAction `json:"actions"`
}

type ChannelActionRequest struct {
	Action     string   `json:"action"`
	ReasonCode string   `json:"reason_code"`
	ReasonText string   `json:"reason_text"`
	StaffRef   string   `json:"staff_ref,omitempty"`
	Category   bool     `json:"category,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

type ChannelChange struct {
	Channel Channel `json:"channel"`
	Changed bool    `json:"changed"`
}

type BlockedTag struct {
	Tag       string    `json:"tag"`
	StaffRef  *string   `json:"staff_ref"`
	CreatedAt time.Time `json:"created_at"`
}

func (c *Client) Channel(ctx context.Context, chatID int64) (ChannelView, error) {
	var out ChannelView
	err := c.do(ctx, http.MethodGet, "/channels/"+id(chatID), nil, &out)
	return out, err
}

func (c *Client) ActOnChannel(ctx context.Context, chatID int64, req ChannelActionRequest) (ChannelChange, error) {
	var out ChannelChange
	err := c.do(ctx, http.MethodPost, "/channels/"+id(chatID)+"/actions", req, &out)
	return out, err
}

func (c *Client) TagBlocklist(ctx context.Context) ([]BlockedTag, error) {
	var out struct {
		Items []BlockedTag `json:"items"`
	}
	err := c.do(ctx, http.MethodGet, "/channel-tag-blocklist", nil, &out)
	return out.Items, err
}

func (c *Client) BlockTag(ctx context.Context, tag, staffRef string) (string, int64, error) {
	var out struct {
		Tag     string `json:"tag"`
		Removed int64  `json:"removed_from_channels"`
	}
	err := c.do(ctx, http.MethodPut, "/channel-tag-blocklist/"+url.PathEscape(tag), map[string]string{"staff_ref": staffRef}, &out)
	return out.Tag, out.Removed, err
}

func (c *Client) UnblockTag(ctx context.Context, tag string) (bool, error) {
	var out struct {
		Removed bool `json:"removed"`
	}
	err := c.do(ctx, http.MethodDelete, "/channel-tag-blocklist/"+url.PathEscape(tag), nil, &out)
	return out.Removed, err
}

func (c *Client) stream(ctx context.Context, path, byteRange string) (*http.Response, error) {
	if c == nil || c.base == "" {
		return nil, ErrNotConfigured
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/internal/v1"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	streaming := *c.http
	streaming.Timeout = 0
	resp, err := streaming.Do(req)
	if err != nil {
		return nil, fmt.Errorf("messenger GET %s: %w", path, err)
	}
	return resp, nil
}

func (c *Client) send(ctx context.Context, method, path string, body any) (*http.Response, error) {
	if c == nil || c.base == "" {
		return nil, ErrNotConfigured
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/internal/v1"+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("messenger %s %s: %w", method, path, err)
	}
	return resp, nil
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	resp, err := c.send(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return failure(resp)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return fmt.Errorf("messenger %s %s: decode: %w", method, path, err)
	}
	return nil
}

func failure(resp *http.Response) error {
	var p struct {
		Error   string `json:"error"`
		Field   string `json:"field"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&p)
	switch resp.StatusCode {
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return &FieldError{Field: p.Field, Message: p.Message}
	}
	return fmt.Errorf("messenger answered %d %s", resp.StatusCode, p.Error)
}
