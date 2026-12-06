package content_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/myronsi/messenger-moderation/internal/content"
)

const requestCopy = `{"chat":{"id":"0","type":"direct"},"request":{"id":"5001","reserved_chat_id":"88"},"messages":[
 {"id":"5001","sender_id":"2","sender_name":"Spammer","sender_username":"spammer","type":"text","text":"send me money","files":[],
  "sent_at":"2026-12-05T10:00:00Z","reported":true,"encrypted":true,"verified":true}]}`

func (e *env) addRequestReport() {
	e.t.Helper()
	e.exec(`INSERT INTO content_reports (id, reporter_id, kind, chat_id, message_id, target_id, reason, content, created_at)
		VALUES (30, 1, 'request', 0, 5001, 2, 'scam', $1, now())`, requestCopy)
}

func TestRequestReportIsListedAndShownLikeADirectMessage(t *testing.T) {
	e := newEnv(t)
	e.addRequestReport()
	open := e.list("open")
	if len(open.Reports) != 3 {
		t.Fatalf("open items: %+v", open.Reports)
	}
	first := open.Reports[0]
	if first.ID != "30" || first.Kind != "request" || first.Excerpt != "send me money" || first.Reports != 1 || first.Target == nil || first.Target.Username != "spammer" {
		t.Fatalf("request item: %+v", first)
	}
	rec := e.do(e.moderator, http.MethodGet, "/api/content-reports/30", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var d struct {
		Kind      string  `json:"kind"`
		ChatID    string  `json:"chat_id"`
		MessageID string  `json:"message_id"`
		ChatTitle *string `json:"chat_title"`
		Reporter  struct {
			Username string `json:"username"`
		} `json:"reporter"`
		Copy struct {
			Request struct {
				ID string `json:"id"`
			} `json:"request"`
			Messages []struct {
				Text     string `json:"text"`
				Verified bool   `json:"verified"`
			} `json:"messages"`
		} `json:"copy"`
		Others []json.RawMessage `json:"other_reports"`
		Files  []json.RawMessage `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d.Kind != "request" || d.ChatID != "0" || d.MessageID != "5001" || d.ChatTitle != nil || d.Reporter.Username != "reporter" {
		t.Fatalf("report: %+v", d)
	}
	if d.Copy.Request.ID != "5001" || len(d.Copy.Messages) != 1 || d.Copy.Messages[0].Text != "send me money" || !d.Copy.Messages[0].Verified {
		t.Fatalf("copy: %+v", d.Copy)
	}
	if len(d.Others) != 0 || len(d.Files) != 0 {
		t.Fatalf("others %d, files %d", len(d.Others), len(d.Files))
	}
}

func TestRequestReportCanBeDismissedButNotRemoved(t *testing.T) {
	e := newEnv(t)
	e.addRequestReport()
	if rec := e.do(e.moderator, http.MethodPost, "/api/content-reports/30/remove", `{"reason_code":"scam","reason_text":"Asking for money"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("remove on a request: %d %s", rec.Code, rec.Body)
	}
	if len(e.remover.calls) != 0 {
		t.Fatalf("messenger calls: %v", e.remover.calls)
	}
	if rec := e.do(e.moderator, http.MethodPost, "/api/content-reports/30/dismiss", `{"note":"A joke between friends."}`); rec.Code != http.StatusNoContent {
		t.Fatalf("dismiss: %d %s", rec.Code, rec.Body)
	}
	if got := e.audit("content_report.dismissed"); len(got) != 1 || got[0]["kind"] != "request" || got[0]["chat_id"] != "0" || got[0]["message_id"] != "5001" {
		t.Fatalf("audit: %v", got)
	}
	if len(e.remover.released) != 0 {
		t.Fatalf("released files of a request report: %v", e.remover.released)
	}
	decided := e.list("decided")
	if len(decided.Reports) != 1 || decided.Reports[0].ID != "30" || decided.Reports[0].Decision.Action != content.ActionNone {
		t.Fatalf("decided: %+v", decided.Reports)
	}
	if open := e.list("open"); len(open.Reports) != 2 {
		t.Fatalf("dismissing the request closed other items: %+v", open.Reports)
	}
}
