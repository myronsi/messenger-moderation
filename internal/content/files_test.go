package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/myronsi/messenger-moderation/internal/messenger"
)

func (e *env) withFiles() {
	e.remover.files = map[int64][]messenger.ReportFile{
		10: {
			{N: 0, AttachmentID: "a0", Kind: "image", Filename: "pills.png", ContentType: "image/png", Size: 3, State: "verified"},
			{N: 1, AttachmentID: "a1", Kind: "file", Filename: "<script>.svg", ContentType: "image/svg+xml", Size: 5, State: "verified"},
			{N: 2, AttachmentID: "a2", Kind: "image", Filename: "swapped.png", ContentType: "image/png", Size: 4, State: "failed"},
			{N: 3, AttachmentID: "a3", Kind: "video", Filename: "", ContentType: "video/mp4", Size: 4, State: "checking"},
		},
	}
	e.remover.bodies = map[string]fakeBody{
		"10/0": {"image/png", "png"},
		"10/1": {"application/octet-stream", "<svg>"},
	}
}

func TestReportPageListsTheReportedFiles(t *testing.T) {
	e := newEnv(t)
	e.withFiles()
	var d struct {
		Files []struct {
			N     int    `json:"n"`
			Kind  string `json:"kind"`
			State string `json:"state"`
		} `json:"files"`
		Unavailable bool `json:"files_unavailable"`
	}
	rec := e.do(e.moderator, http.MethodGet, "/api/content-reports/10", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, err)
	}
	if len(d.Files) != 4 || d.Files[2].State != "failed" || d.Files[3].Kind != "video" || d.Unavailable {
		t.Fatalf("files: %+v", d)
	}
	if got := e.audit("content_report_file.viewed"); len(got) != 0 {
		t.Fatalf("listing the files logged a view: %v", got)
	}

	e.remover.filesErr = errors.New("connection refused")
	rec = e.do(e.moderator, http.MethodGet, "/api/content-reports/10", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || rec.Code != http.StatusOK || !d.Unavailable || len(d.Files) != 0 {
		t.Fatalf("messenger down: %d %+v", rec.Code, d)
	}
	e.remover.filesErr = messenger.ErrNotFound
	rec = e.do(e.moderator, http.MethodGet, "/api/content-reports/10", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || d.Unavailable || len(d.Files) != 0 {
		t.Fatalf("messenger without report files: %+v", d)
	}
}

func TestReportedFilesAreServedSafelyAndLogged(t *testing.T) {
	e := newEnv(t)
	e.withFiles()
	rec := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/0", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "png" {
		t.Fatalf("image: %d %s", rec.Code, rec.Body)
	}
	h := rec.Header()
	if h.Get("Content-Type") != "image/png" || h.Get("Content-Disposition") != `inline; filename=pills.png` ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" || h.Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
		t.Fatalf("image headers: %v", h)
	}

	rec = e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/1", "")
	h = rec.Header()
	if rec.Code != http.StatusOK || h.Get("Content-Type") != "application/octet-stream" || h.Get("Content-Disposition") != `attachment; filename="<script>.svg"` ||
		h.Get("Content-Security-Policy") != "sandbox; default-src 'none'" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("svg: %d %v", rec.Code, h)
	}

	for _, n := range []string{"2", "3"} {
		if rec := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/"+n, ""); rec.Code != http.StatusConflict {
			t.Fatalf("file %s that is not verified: %d %s", n, rec.Code, rec.Body)
		}
	}
	for _, n := range []string{"4", "10", "-1", "x"} {
		if rec := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/"+n, ""); rec.Code != http.StatusNotFound {
			t.Fatalf("file %s: %d", n, rec.Code)
		}
	}
	if rec := e.do(nil, http.MethodGet, "/api/content-reports/10/files/0", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without a staff session: %d", rec.Code)
	}

	logged := e.audit("content_report_file.viewed")
	if len(logged) != 2 || logged[0]["_target"] != "10" || logged[0]["attachment_id"] != "a0" || logged[0]["n"] != float64(0) ||
		logged[1]["attachment_id"] != "a1" || logged[1]["content_type"] != "image/svg+xml" {
		t.Fatalf("views logged: %v", logged)
	}
}

func TestDecisionsReleaseTheFilesOfEveryReportOnTheItem(t *testing.T) {
	e := newEnv(t)
	e.withFiles()
	if rec := e.do(e.moderator, http.MethodPost, "/api/content-reports/10/dismiss", `{"note":""}`); rec.Code != http.StatusNoContent {
		t.Fatalf("dismiss: %d %s", rec.Code, rec.Body)
	}
	if slices.Sort(e.remover.released); !slices.Equal(e.remover.released, []int64{10, 11}) {
		t.Fatalf("released after dismissal: %v", e.remover.released)
	}
	e.remover.released = nil
	if rec := e.do(e.moderator, http.MethodPost, "/api/content-reports/11/remove", `{"reason_code":"illegal","reason_text":"Drugs"}`); rec.Code != http.StatusOK {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if slices.Sort(e.remover.released); !slices.Equal(e.remover.released, []int64{10, 11}) {
		t.Fatalf("released after removal: %v", e.remover.released)
	}
	e.remover.released = nil
	e.remover.err = messenger.ErrNotFound
	if rec := e.do(e.moderator, http.MethodPost, "/api/content-reports/10/remove", `{"reason_code":"illegal","reason_text":"Drugs"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("failed removal: %d", rec.Code)
	}
	if len(e.remover.released) != 0 {
		t.Fatalf("a failed removal released files: %v", e.remover.released)
	}
}

func TestReportedFileStreamHasADeadline(t *testing.T) {
	e := newEnv(t)
	e.withFiles()
	if rec := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/0", ""); rec.Code != http.StatusOK {
		t.Fatalf("image: %d %s", rec.Code, rec.Body)
	}
	if e.remover.deadline <= 0 || e.remover.deadline > 10*time.Minute {
		t.Fatalf("the upstream stream runs without a deadline: %v", e.remover.deadline)
	}
}

func TestDecidedReportRetriesAFailedRelease(t *testing.T) {
	e := newEnv(t)
	e.withFiles()
	e.remover.releaseErr = errors.New("connection refused")
	if rec := e.do(e.moderator, http.MethodPost, "/api/content-reports/10/dismiss", `{"note":""}`); rec.Code != http.StatusNoContent {
		t.Fatalf("dismiss: %d %s", rec.Code, rec.Body)
	}
	var d struct {
		Files          []json.RawMessage `json:"files"`
		ReleasePending bool              `json:"release_pending"`
	}
	e.remover.released = nil
	rec := e.do(e.moderator, http.MethodGet, "/api/content-reports/10", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, err)
	}
	if !d.ReleasePending || len(d.Files) != 4 || !slices.Equal(e.remover.released, []int64{10}) {
		t.Fatalf("still failing: pending %v, %d files, released %v", d.ReleasePending, len(d.Files), e.remover.released)
	}

	e.remover.releaseErr = nil
	e.remover.released = nil
	rec = e.do(e.moderator, http.MethodGet, "/api/content-reports/10", "")
	d.Files, d.ReleasePending = nil, false
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || d.ReleasePending || len(d.Files) != 0 || !slices.Equal(e.remover.released, []int64{10}) {
		t.Fatalf("retry on open: pending %v, %d files, released %v, %v", d.ReleasePending, len(d.Files), e.remover.released, err)
	}

	e.remover.released = nil
	rec = e.do(e.moderator, http.MethodGet, "/api/content-reports/12", "")
	if rec.Code == http.StatusOK && len(e.remover.released) != 0 {
		t.Fatalf("an undecided report released files: %v", e.remover.released)
	}
}

func TestReportedFileRangesAreRelayedAndViewsLoggedOnce(t *testing.T) {
	e := newEnv(t)
	e.withFiles()
	e.remover.bodies["10/0"] = fakeBody{"video/mp4", "0123456789"}
	whole := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/0", "")
	if whole.Code != http.StatusOK || whole.Body.String() != "0123456789" || whole.Header().Get("Accept-Ranges") != "bytes" {
		t.Fatalf("whole: %d %v %q", whole.Code, whole.Header(), whole.Body)
	}
	part := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/0", "", "Range", "bytes=4-")
	h := part.Header()
	if part.Code != http.StatusPartialContent || part.Body.String() != "456789" || h.Get("Content-Range") != "bytes 4-9/10" ||
		h.Get("Content-Length") != "6" || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("range: %d %v %q", part.Code, h, part.Body)
	}
	past := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/0", "", "Range", "bytes=40-")
	if past.Code != http.StatusRequestedRangeNotSatisfiable || past.Header().Get("Content-Range") != "bytes */10" || past.Body.Len() != 0 {
		t.Fatalf("range past the end: %d %v %q", past.Code, past.Header(), past.Body)
	}
	if odd := e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/0", "", "Range", "bytes=0-1,4-5"); odd.Code != http.StatusOK {
		t.Fatalf("multiple ranges: %d", odd.Code)
	}
	if !slices.Equal(e.remover.ranges, []string{"", "bytes=4-", "bytes=40-", ""}) {
		t.Fatalf("ranges sent to Messenger: %q", e.remover.ranges)
	}
	if logged := e.audit("content_report_file.viewed"); len(logged) != 1 || logged[0]["n"] != float64(0) {
		t.Fatalf("four requests for one file logged %d views: %v", len(logged), logged)
	}
	e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/1", "")
	if logged := e.audit("content_report_file.viewed"); len(logged) != 2 || logged[1]["n"] != float64(1) {
		t.Fatalf("another file of the report: %v", logged)
	}
	if _, err := e.mod.Exec(context.Background(), `ALTER TABLE audit_log DISABLE TRIGGER audit_log_guard`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.mod.Exec(context.Background(), `UPDATE audit_log SET created_at = now() - interval '11 minutes' WHERE action = 'content_report_file.viewed'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.mod.Exec(context.Background(), `ALTER TABLE audit_log ENABLE TRIGGER audit_log_guard`); err != nil {
		t.Fatal(err)
	}
	e.do(e.moderator, http.MethodGet, "/api/content-reports/10/files/0", "", "Range", "bytes=2-")
	if logged := e.audit("content_report_file.viewed"); len(logged) != 3 {
		t.Fatalf("a view after the window was not logged: %v", logged)
	}
}
