package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/11DingKing/yangquan-summer-care/internal/service"
)

type Readiness interface {
	Ping(context.Context) error
}

type Server struct {
	http        *http.Server
	application *service.Service
	readiness   Readiness
	logger      *slog.Logger
}

func New(address string, application *service.Service, readiness Readiness, logger *slog.Logger) *Server {
	server := &Server{application: application, readiness: readiness, logger: logger}
	router := http.NewServeMux()
	server.register(router)
	server.http = &http.Server{
		Addr: address, Handler: middleware(logger, application, router),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	return server
}

func (s *Server) ListenAndServe() error { return s.http.ListenAndServe() }

func (s *Server) Shutdown(ctx context.Context) error { return s.http.Shutdown(ctx) }

func (s *Server) Handler() http.Handler { return s.http.Handler }

func (s *Server) register(router *http.ServeMux) {
	router.HandleFunc("GET /healthz", s.health)
	router.HandleFunc("GET /readyz", s.ready)
	router.HandleFunc("POST /v1/sessions/login", s.login)
	router.HandleFunc("POST /v1/sessions/logout", s.logout)
	router.HandleFunc("POST /v1/users", s.registerUser)
	router.HandleFunc("GET /v1/plans", s.listPlans)
	router.HandleFunc("POST /v1/plans", s.createPlan)
	router.HandleFunc("POST /v1/plans/{id}/{action}", s.changePlan)
	// Summer-care vocabulary aliases keep the public API aligned with the
	// Yangquan托管业务 while retaining the stable internal aggregate names.
	router.HandleFunc("GET /v1/care-programs", s.listPlans)
	router.HandleFunc("POST /v1/care-programs", s.createPlan)
	router.HandleFunc("POST /v1/care-programs/{id}/{action}", s.changePlan)
	router.HandleFunc("POST /v1/zones", s.createZone)
	router.HandleFunc("POST /v1/plans/{id}/zones/{zoneID}", s.attachZone)
	router.HandleFunc("POST /v1/districts", s.createZone)
	router.HandleFunc("POST /v1/care-programs/{id}/districts/{zoneID}", s.attachZone)
	router.HandleFunc("POST /v1/shelters", s.createShelter)
	router.HandleFunc("POST /v1/shelters/{id}/{action}", s.changeShelter)
	router.HandleFunc("GET /v1/shelters", s.findShelters)
	router.HandleFunc("POST /v1/host-sites", s.createShelter)
	router.HandleFunc("POST /v1/host-sites/{id}/{action}", s.changeShelter)
	router.HandleFunc("GET /v1/host-sites", s.findShelters)
	router.HandleFunc("POST /v1/shelter-applications", s.submitApplication)
	router.HandleFunc("POST /v1/shelter-applications/{id}/{action}", s.changeApplication)
	router.HandleFunc("POST /v1/registrations", s.submitApplication)
	router.HandleFunc("POST /v1/registrations/{id}/{action}", s.changeApplication)
	router.HandleFunc("GET /v1/resource-tasks", s.listResourceTasks)
	router.HandleFunc("POST /v1/resource-tasks", s.createResourceTask)
	router.HandleFunc("POST /v1/resource-tasks/{id}/{action}", s.changeResourceTask)
	router.HandleFunc("GET /v1/course-tasks", s.listResourceTasks)
	router.HandleFunc("POST /v1/course-tasks", s.createResourceTask)
	router.HandleFunc("POST /v1/course-tasks/{id}/{action}", s.changeResourceTask)
	router.HandleFunc("GET /v1/incidents", s.listIncidents)
	router.HandleFunc("POST /v1/incidents", s.reportIncident)
	router.HandleFunc("POST /v1/incidents/{id}/{action}", s.changeIncident)
	router.HandleFunc("GET /v1/safety-incidents", s.listIncidents)
	router.HandleFunc("POST /v1/safety-incidents", s.reportIncident)
	router.HandleFunc("POST /v1/safety-incidents/{id}/{action}", s.changeIncident)
}

func (s *Server) health(response http.ResponseWriter, request *http.Request) {
	writeJSON(response, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) ready(response http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithTimeout(request.Context(), 2*time.Second)
	defer cancel()
	if err := s.readiness.Ping(ctx); err != nil {
		writeError(response, request, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]string{"status": "ready"})
}
