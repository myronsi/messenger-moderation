package channels

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/myronsi/messenger-moderation/internal/httpserver"
	"github.com/myronsi/messenger-moderation/internal/staff"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func Register(mux *http.ServeMux, s *httpserver.Server, svc *Service, log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	h := &Handler{svc: svc, log: log}
	mux.Handle("GET /api/channels/{id}", s.RequireStaff(http.HandlerFunc(h.get)))
	mux.Handle("POST /api/channels/{id}/actions", s.RequireStaff(http.HandlerFunc(h.act)))
	mux.Handle("GET /api/channel-tags/blocked", s.RequireStaff(http.HandlerFunc(h.tags)))
	mux.Handle("PUT /api/channel-tags/blocked/{tag}", s.RequireStaff(http.HandlerFunc(h.block)))
	mux.Handle("DELETE /api/channel-tags/blocked/{tag}", s.RequireStaff(http.HandlerFunc(h.unblock)))
}

func current(r *http.Request) staff.Staff {
	st, _ := httpserver.StaffFrom(r.Context())
	return st
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpserver.WriteError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, ErrNotFound):
		httpserver.WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrUnavailable):
		httpserver.WriteError(w, http.StatusServiceUnavailable, "messenger_unavailable", "Messenger is not connected")
	default:
		h.log.ErrorContext(r.Context(), "channel request failed", "route", r.URL.Path, "error", err)
		httpserver.WriteError(w, http.StatusBadGateway, "decision_failed", "the request could not be completed; reload the channel before trying again")
	}
}

func chatID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpserver.WriteError(w, http.StatusNotFound, "not_found", "no channel with this ID")
		return 0, false
	}
	return id, true
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := chatID(w, r)
	if !ok {
		return
	}
	v, err := h.svc.Get(r.Context(), current(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, v)
}

func (h *Handler) act(w http.ResponseWriter, r *http.Request) {
	id, ok := chatID(w, r)
	if !ok {
		return
	}
	var body ActionRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "invalid_request", "the request body is not valid JSON")
		return
	}
	res, err := h.svc.Act(r.Context(), current(r), id, body)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) tags(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Tags(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"tags": list})
}

func (h *Handler) block(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.Block(r.Context(), current(r), r.PathValue("tag"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) unblock(w http.ResponseWriter, r *http.Request) {
	removed, err := h.svc.Unblock(r.Context(), current(r), r.PathValue("tag"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"removed": removed})
}
