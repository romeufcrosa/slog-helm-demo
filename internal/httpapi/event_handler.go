package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"slog-helm-demo/internal/core/service"
	"slog-helm-demo/internal/logging"
	"slog-helm-demo/internal/platformtid"
)

// EventHandler exposes HTTP endpoints for creating events.
type EventHandler struct {
	service *service.EventService
	logger  *slog.Logger
}

func NewEventHandler(svc *service.EventService, logger *slog.Logger) *EventHandler {
	return &EventHandler{service: svc, logger: logger}
}

func (h *EventHandler) Create(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	tid := platformtid.FromContext(r.Context())
	var req struct {
		Source  string `json:"source"`
		Payload string `json:"payload"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.respondError(r, w, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	cmd := service.CreateEventCommand{
		PlatformTID: tid,
		Source:      req.Source,
		Payload:     req.Payload,
	}
	evt, err := h.service.Process(r.Context(), cmd)
	if err != nil {
		h.respondError(r, w, http.StatusBadRequest, err.Error(), err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(evt)
}

func (h *EventHandler) respondError(r *http.Request, w http.ResponseWriter, status int, message string, err error) {
	logging.FromContextOr(r.Context(), h.logger).Error(
		"request failed",
		slog.Int("status", status),
		slog.String("error", err.Error()),
	)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
