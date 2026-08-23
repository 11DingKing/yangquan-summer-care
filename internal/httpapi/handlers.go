package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/incident"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/resource"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/response"
	"github.com/11DingKing/yangquan-summer-care/internal/pagination"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
)

func (s *Server) login(responseWriter http.ResponseWriter, request *http.Request) {
	var input service.LoginInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	result, err := s.application.Login(request.Context(), input)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, result)
}

func (s *Server) logout(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	if err := s.application.Logout(request.Context(), actor, bearerToken(request)); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	responseWriter.WriteHeader(http.StatusNoContent)
}

func (s *Server) registerUser(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Username    string        `json:"username"`
		DisplayName string        `json:"display_name"`
		Password    string        `json:"password"`
		Role        identity.Role `json:"role"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.RegisterUser(request.Context(), actor, service.RegisterUserInput{TenantID: actor.TenantID, Username: body.Username, DisplayName: body.DisplayName, Password: body.Password, Role: body.Role})
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusCreated, value)
}

func (s *Server) createPlan(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Name         string         `json:"name"`
		StormName    string         `json:"storm_name"`
		ProgramTheme string         `json:"program_theme"`
		Level        response.Level `json:"level"`
		StartsAt     time.Time      `json:"starts_at"`
		EndsAt       time.Time      `json:"ends_at"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	if body.StormName == "" {
		body.StormName = body.ProgramTheme
	}
	value, err := s.application.CreatePlan(request.Context(), actor, service.CreatePlanInput{Name: body.Name, StormName: body.StormName, Level: body.Level, StartsAt: body.StartsAt, EndsAt: body.EndsAt})
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusCreated, value)
}

func (s *Server) listPlans(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	page, err := pageRequest(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.ListPlans(request.Context(), actor, response.Status(request.URL.Query().Get("status")), page)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func (s *Server) changePlan(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Version int64          `json:"version"`
		Level   response.Level `json:"level"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var value any
	switch request.PathValue("action") {
	case "activate":
		value, err = s.application.ActivatePlan(request.Context(), actor, request.PathValue("id"), body.Version)
	case "standby":
		value, err = s.application.StandbyPlan(request.Context(), actor, request.PathValue("id"), body.Version)
	case "escalate":
		value, err = s.application.EscalatePlan(request.Context(), actor, request.PathValue("id"), body.Level, body.Version)
	case "close":
		value, err = s.application.ClosePlan(request.Context(), actor, request.PathValue("id"), body.Version)
	default:
		err = common.ErrNotFound
	}
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func (s *Server) createZone(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Code      string `json:"code"`
		Name      string `json:"name"`
		Coastal   bool   `json:"coastal"`
		RiskLevel int    `json:"risk_level"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.CreateZone(request.Context(), actor, body.Code, body.Name, body.Coastal, body.RiskLevel)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusCreated, value)
}

func (s *Server) attachZone(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Priority int `json:"priority"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	if err := s.application.AttachZone(request.Context(), actor, request.PathValue("id"), request.PathValue("zoneID"), body.Priority); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	responseWriter.WriteHeader(http.StatusNoContent)
}

func (s *Server) createShelter(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body service.CreateShelterInput
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.CreateShelter(request.Context(), actor, body)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusCreated, value)
}

func (s *Server) changeShelter(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Version int64 `json:"version"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var value any
	switch request.PathValue("action") {
	case "open":
		value, err = s.application.OpenShelter(request.Context(), actor, request.PathValue("id"), body.Version)
	case "close":
		value, err = s.application.CloseShelter(request.Context(), actor, request.PathValue("id"), body.Version)
	default:
		err = common.ErrNotFound
	}
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func (s *Server) findShelters(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	minimum, err := strconv.Atoi(defaultString(request.URL.Query().Get("minimum"), "1"))
	if err != nil {
		writeError(responseWriter, request, common.ErrInvalid)
		return
	}
	values, err := s.application.FindShelters(request.Context(), actor, request.URL.Query().Get("zone_id"), request.URL.Query().Get("accessible") == "true", request.URL.Query().Get("medical") == "true", minimum)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, map[string]any{"items": values})
}

func (s *Server) submitApplication(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body service.SubmitApplicationInput
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	body.IdempotencyKey = request.Header.Get("Idempotency-Key")
	value, err := s.application.SubmitApplication(request.Context(), actor, body)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusCreated, value)
}

func (s *Server) changeApplication(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Version        int64  `json:"version"`
		ShelterID      string `json:"shelter_id"`
		ShelterVersion int64  `json:"shelter_version"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var value any
	switch request.PathValue("action") {
	case "assign":
		value, err = s.application.AssignApplication(request.Context(), actor, request.PathValue("id"), body.ShelterID, body.Version, body.ShelterVersion)
	case "check-in":
		value, err = s.application.CheckInApplication(request.Context(), actor, request.PathValue("id"), body.Version, body.ShelterVersion)
	case "cancel":
		value, err = s.application.CancelApplication(request.Context(), actor, request.PathValue("id"), body.Version)
	default:
		err = common.ErrNotFound
	}
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func (s *Server) createResourceTask(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body service.CreateTaskInput
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.CreateResourceTask(request.Context(), actor, body)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusCreated, value)
}

func (s *Server) listResourceTasks(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	page, err := pageRequest(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.ListResourceTasks(request.Context(), actor, resource.TaskStatus(request.URL.Query().Get("status")), page)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func (s *Server) changeResourceTask(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Version   int64  `json:"version"`
		VehicleID string `json:"vehicle_id"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var value any
	switch request.PathValue("action") {
	case "approve":
		value, err = s.application.ApproveResourceTask(request.Context(), actor, request.PathValue("id"), body.Version)
	case "queue":
		value, err = s.application.QueueResourceTask(request.Context(), actor, request.PathValue("id"), body.VehicleID, body.Version)
	case "cancel":
		value, err = s.application.CancelResourceTask(request.Context(), actor, request.PathValue("id"), body.Version)
	default:
		err = common.ErrNotFound
	}
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func (s *Server) reportIncident(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body service.ReportIncidentInput
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.ReportIncident(request.Context(), actor, body)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusCreated, value)
}

func (s *Server) listIncidents(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	page, err := pageRequest(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	value, err := s.application.ListIncidents(request.Context(), actor, request.URL.Query().Get("zone_id"), incident.Status(request.URL.Query().Get("status")), page)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func (s *Server) changeIncident(responseWriter http.ResponseWriter, request *http.Request) {
	actor, err := actorFrom(request)
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var body struct {
		Version           int64             `json:"version"`
		AssigneeID        string            `json:"assignee_id"`
		Severity          incident.Severity `json:"severity"`
		AdditionalActions int               `json:"additional_actions"`
		Resolution        string            `json:"resolution"`
		Reviewed          bool              `json:"reviewed"`
	}
	if err := decodeJSON(request, &body); err != nil {
		writeError(responseWriter, request, err)
		return
	}
	var value any
	switch request.PathValue("action") {
	case "assign":
		value, err = s.application.AssignIncident(request.Context(), actor, request.PathValue("id"), body.AssigneeID, body.Version)
	case "escalate":
		value, err = s.application.EscalateIncident(request.Context(), actor, request.PathValue("id"), body.Severity, body.AdditionalActions, body.Version)
	case "resolve":
		value, err = s.application.ResolveIncident(request.Context(), actor, request.PathValue("id"), body.Resolution, body.Version)
	case "close":
		value, err = s.application.CloseIncident(request.Context(), actor, request.PathValue("id"), body.Reviewed, body.Version)
	default:
		err = common.ErrNotFound
	}
	if err != nil {
		writeError(responseWriter, request, err)
		return
	}
	writeJSON(responseWriter, http.StatusOK, value)
}

func pageRequest(request *http.Request) (pagination.Request, error) {
	limit, err := strconv.Atoi(defaultString(request.URL.Query().Get("limit"), "50"))
	if err != nil {
		return pagination.Request{}, common.ErrInvalid
	}
	return pagination.Request{Limit: limit, Cursor: request.URL.Query().Get("cursor"), Sort: request.URL.Query().Get("sort"), Order: request.URL.Query().Get("order")}.Normalize()
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
