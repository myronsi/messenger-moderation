package channels_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"

	"github.com/myronsi/messenger-moderation/internal/channels"
	"github.com/myronsi/messenger-moderation/internal/httpserver"
	"github.com/myronsi/messenger-moderation/internal/messenger"
	"github.com/myronsi/messenger-moderation/internal/staff"
	"github.com/myronsi/messenger-moderation/internal/testdb"
)

const (
	password = "a long enough password"
	origin   = "https://moderation.example.com"
)

type fakeMessenger struct {
	acts    []messenger.ChannelActionRequest
	blocked map[string]bool
}

func (f *fakeMessenger) Channel(_ context.Context, chatID int64) (messenger.ChannelView, error) {
	if chatID != 70 {
		return messenger.ChannelView{}, messenger.ErrNotFound
	}
	name := "News"
	return messenger.ChannelView{Channel: messenger.Channel{ChatID: "70", Name: &name, Tags: []string{"go"}}, Actions: []messenger.ChannelAction{}}, nil
}

func (f *fakeMessenger) ActOnChannel(_ context.Context, chatID int64, req messenger.ChannelActionRequest) (messenger.ChannelChange, error) {
	if chatID != 70 {
		return messenger.ChannelChange{}, messenger.ErrNotFound
	}
	f.acts = append(f.acts, req)
	now := time.Now()
	return messenger.ChannelChange{Channel: messenger.Channel{ChatID: "70", SuspendedAt: &now}, Changed: true}, nil
}

func (f *fakeMessenger) TagBlocklist(context.Context) ([]messenger.BlockedTag, error) {
	out := []messenger.BlockedTag{}
	for t := range f.blocked {
		out = append(out, messenger.BlockedTag{Tag: t})
	}
	return out, nil
}

func (f *fakeMessenger) BlockTag(_ context.Context, tag, _ string) (string, int64, error) {
	cleaned := strings.ToLower(strings.ReplaceAll(tag, " ", ""))
	f.blocked[cleaned] = true
	return cleaned, 3, nil
}

func (f *fakeMessenger) UnblockTag(_ context.Context, tag string) (bool, error) {
	had := f.blocked[tag]
	delete(f.blocked, tag)
	return had, nil
}

type env struct {
	t       *testing.T
	mod     *pgxpool.Pool
	m       *fakeMessenger
	handler http.Handler
	cookie  *http.Cookie
}

func newEnv(t *testing.T) *env {
	t.Helper()
	mod, _ := testdb.New(t)
	svc, err := staff.NewService(mod, []byte("0123456789abcdef0123456789abcdef"), 12*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	signed := time.Now()
	created, err := svc.Create(ctx, staff.NewStaff{Username: "helper", Password: password, Role: staff.RoleModerator, ConfidentialityOn: &signed})
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(created.TOTPSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.Login(ctx, "helper", password, code, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, mod: mod, m: &fakeMessenger{blocked: map[string]bool{}}, cookie: &http.Cookie{Name: httpserver.SessionCookie, Value: session.Token}}
	channelSvc := channels.NewService(mod, e.m, nil)
	e.handler = httpserver.New(httpserver.Deps{
		Staff: svc, PublicOrigin: origin,
		Register: func(mux *http.ServeMux, s *httpserver.Server) { channels.Register(mux, s, channelSvc, nil) },
	})
	return e
}

func (e *env) do(method, target, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Origin", origin)
	if e.cookie != nil {
		req.AddCookie(e.cookie)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *env) audited(action string) []map[string]any {
	e.t.Helper()
	rows, err := e.mod.Query(context.Background(), `SELECT details FROM audit_log WHERE action = $1 ORDER BY id`, action)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			e.t.Fatal(err)
		}
		d := map[string]any{}
		if err := json.Unmarshal(raw, &d); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

func TestChannelPageAndActions(t *testing.T) {
	e := newEnv(t)
	if rec := e.do(http.MethodGet, "/api/channels/70", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"News"`) {
		t.Fatalf("channel: %d %s", rec.Code, rec.Body)
	}
	if len(e.audited("channel.viewed")) != 1 {
		t.Fatal("viewing a channel was not audited")
	}
	if rec := e.do(http.MethodGet, "/api/channels/71", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown channel: %d %s", rec.Code, rec.Body)
	}

	rec := e.do(http.MethodPost, "/api/channels/70/actions", `{"action":"suspend","reason_code":"scam","reason_text":"Fake giveaways"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"changed":true`) {
		t.Fatalf("suspend: %d %s", rec.Code, rec.Body)
	}
	if len(e.m.acts) != 1 || e.m.acts[0].StaffRef == "" || e.m.acts[0].ReasonText != "Fake giveaways" {
		t.Fatalf("sent to Messenger: %+v", e.m.acts)
	}
	if got := e.audited("channel.suspend"); len(got) != 1 || got[0]["reason_code"] != "scam" || got[0]["changed"] != true {
		t.Fatalf("suspend audit: %v", got)
	}

	if rec := e.do(http.MethodPost, "/api/channels/70/actions", `{"action":"remove_topics","reason_code":"spam","tags":["Go"]}`); rec.Code != http.StatusOK {
		t.Fatalf("remove topics: %d %s", rec.Code, rec.Body)
	}
	if last := e.m.acts[len(e.m.acts)-1]; len(last.Tags) != 1 || last.Category {
		t.Fatalf("topics sent: %+v", last)
	}
	for name, body := range map[string]string{
		"unknown action": `{"action":"delete","reason_code":"spam"}`,
		"unknown rule":   `{"action":"suspend","reason_code":"boring"}`,
		"empty topics":   `{"action":"remove_topics","reason_code":"spam"}`,
		"unknown field":  `{"action":"suspend","reason_code":"spam","extra":1}`,
	} {
		if rec := e.do(http.MethodPost, "/api/channels/70/actions", body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if len(e.m.acts) != 2 {
		t.Fatalf("refused requests reached Messenger: %d", len(e.m.acts))
	}

	e.cookie = nil
	if rec := e.do(http.MethodGet, "/api/channels/70", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without a session: %d", rec.Code)
	}
}

func TestTagBlocklist(t *testing.T) {
	e := newEnv(t)
	rec := e.do(http.MethodPut, "/api/channel-tags/blocked/Bad%20Word", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tag":"badword"`) || !strings.Contains(rec.Body.String(), `"removed_from_channels":3`) {
		t.Fatalf("block: %d %s", rec.Code, rec.Body)
	}
	if got := e.audited("channel_tag.blocked"); len(got) != 1 {
		t.Fatalf("block audit: %v", got)
	}
	if rec := e.do(http.MethodGet, "/api/channel-tags/blocked", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "badword") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := e.do(http.MethodDelete, "/api/channel-tags/blocked/badword", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"removed":true`) {
		t.Fatalf("unblock: %d %s", rec.Code, rec.Body)
	}
	if got := e.audited("channel_tag.unblocked"); len(got) != 1 {
		t.Fatalf("unblock audit: %v", got)
	}
}
