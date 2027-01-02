package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sovereign/internal/supervisor"
	"strings"
	"time"
)

func extractServiceID(r *http.Request, action string) string {
	id := r.PathValue("id")
	if id != "" {
		return id
	}
	// Fallback parsing for /api/v1/services/{id}/{action} or /api/v1/services/{id}
	path := strings.Trim(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == "services" && i+1 < len(parts) {
			val := parts[i+1]
			if val != action {
				return val
			}
		}
	}
	return ""
}

func (s *Server) handleListServices(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	services, err := mgr.ListServices(r.Context())
	if err != nil {
		s.logger.Error("failed to list services", "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Failed to retrieve service list", r.URL.Path)
		return
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"services": services,
	})
}

func (s *Server) handleGetService(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	svc, err := mgr.GetService(r.Context(), id)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		s.logger.Error("failed to get service", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Unable to retrieve status for this service right now. Please try again in a moment.", r.URL.Path)
		return
	}

	s.writeJSON(w, http.StatusOK, svc)
}

// detachedServiceCtx returns a context decoupled from client HTTP disconnects so
// multi-GB OCI image pulls (e.g. open-webui) are not aborted mid-flight while
// still honoring daemon shutdown (s.bgCtx) and an explicit upper bound.
func (s *Server) detachedServiceCtx(r *http.Request, timeout time.Duration) (context.Context, context.CancelFunc) {
	s.mu.RLock()
	base := s.bgCtx
	s.mu.RUnlock()
	if base == nil || base.Err() != nil {
		base = context.WithoutCancel(r.Context())
	}
	return context.WithTimeout(base, timeout)
}

func (s *Server) handleActivateService(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "activate")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	// Local add-on builds (e.g., sovereign-ripper) can take 1-2 minutes; run detached from r.Context()
	// so browser refreshes or proxy timeouts never cancel an in-flight Docker build.
	normalizedID := strings.ToLower(strings.TrimSpace(id))
	if normalizedID == supervisor.ServiceRipper || normalizedID == "optical" || normalizedID == "dvd" || normalizedID == "disc-ripper" {
		if cur, gErr := mgr.GetService(r.Context(), supervisor.ServiceRipper); gErr == nil && cur != nil && !cur.ImageDownloaded {
			if cur.Status == supervisor.StatusStarting {
				s.writeJSON(w, http.StatusAccepted, cur)
				return
			}
			started := s.startBackgroundTask(func(bgCtx context.Context) {
				buildCtx, cancel := context.WithTimeout(bgCtx, 15*time.Minute)
				defer cancel()
				if _, actErr := mgr.ActivateService(buildCtx, supervisor.ServiceRipper); actErr != nil {
					s.logger.Error("background optical ripper build/activation failed", "service", supervisor.ServiceRipper, "error", actErr)
					return
				}
				syncCtx, syncCancel := context.WithTimeout(bgCtx, 5*time.Second)
				defer syncCancel()
				_ = s.syncIngressRoutes(syncCtx)
			})
			if !started {
				s.writeProblem(w, http.StatusServiceUnavailable, "Service Unavailable", "Appliance is shutting down; please try again after restart.", r.URL.Path)
				return
			}
			cur.Status = supervisor.StatusStarting
			s.writeJSON(w, http.StatusAccepted, cur)
			return
		}
	}

	actCtx, actCancel := s.detachedServiceCtx(r, 20*time.Minute)
	defer actCancel()

	svc, err := mgr.ActivateService(actCtx, id)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		if errors.Is(err, supervisor.ErrBuildFailed) {
			s.logger.Error("failed to build local add-on image for service", "service", id, "error", err)
			s.writeProblem(w, http.StatusBadGateway, "Add-on Build Failed", "Unable to build the optional Disc Ripper add-on right now. Check that Docker can access the host build files and try again.", r.URL.Path)
			return
		}
		if errors.Is(err, supervisor.ErrPullFailed) {
			s.logger.Error("failed to pull OCI image for service", "service", id, "error", err)
			s.writeProblem(w, http.StatusBadGateway, "Image Pull Failed", "Unable to download the service image right now. Please check your internet connection and try again.", r.URL.Path)
			return
		}
		s.logger.Error("failed to activate service", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Unable to activate this service right now. Please try again in a moment.", r.URL.Path)
		return
	}

	syncCtx, syncCancel := s.detachedServiceCtx(r, 5*time.Second)
	defer syncCancel()
	s.syncIngressRoutes(syncCtx)

	s.writeJSON(w, http.StatusOK, svc)
}

func (s *Server) handleDeactivateService(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "deactivate")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	svc, err := mgr.DeactivateService(r.Context(), id)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		s.logger.Error("failed to deactivate service", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Unable to deactivate this service right now. Please try again in a moment.", r.URL.Path)
		return
	}

	s.syncIngressRoutes(r.Context())

	s.writeJSON(w, http.StatusOK, svc)
}

func (s *Server) handleRestartService(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "restart")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	restartCtx, restartCancel := s.detachedServiceCtx(r, 20*time.Minute)
	defer restartCancel()

	svc, err := mgr.RestartService(restartCtx, id)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		if errors.Is(err, supervisor.ErrInactiveService) || strings.Contains(err.Error(), "cannot restart inactive service") {
			s.logger.Warn("attempted to restart inactive service", "service", id, "error", err)
			s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "This service is not currently running and cannot be restarted.", r.URL.Path)
			return
		}
		s.logger.Error("failed to restart service", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Unable to restart this service right now. Please try again in a moment.", r.URL.Path)
		return
	}

	syncCtx, syncCancel := s.detachedServiceCtx(r, 5*time.Second)
	defer syncCancel()
	s.syncIngressRoutes(syncCtx)

	s.writeJSON(w, http.StatusOK, svc)
}

func (s *Server) handleRefreshService(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "refresh")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	err := mgr.RefreshService(r.Context(), id)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		if errors.Is(err, supervisor.ErrInvalidOperation) {
			s.logger.Warn("invalid service refresh operation", "service", id, "error", err)
			s.writeProblem(w, http.StatusBadRequest, "Invalid Operation", "Library refresh is not supported for this service.", r.URL.Path)
			return
		}
		if errors.Is(err, supervisor.ErrServiceInactive) || errors.Is(err, supervisor.ErrInactiveService) {
			s.writeProblem(w, http.StatusServiceUnavailable, "Service Inactive", fmt.Sprintf("Service '%s' is not active", id), r.URL.Path)
			return
		}
		s.logger.Error("failed to refresh service library", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Refresh Failed", "Unable to refresh this service library right now. Please try again in a moment.", r.URL.Path)
		return
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   id,
		"refreshed": true,
	})
}

// ServiceUpgradeRequest matches the OpenAPI 3.1 contract.
type ServiceUpgradeRequest struct {
	ImageTag string `json:"image_tag,omitempty"`
	Image    string `json:"image,omitempty"`
}

func (s *Server) handleUpgradeService(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "upgrade")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	var req ServiceUpgradeRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON payload", r.URL.Path)
			return
		}
	}

	imageTag := req.ImageTag
	if imageTag == "" {
		imageTag = req.Image
	}

	rev, err := mgr.UpgradeService(r.Context(), id, imageTag)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		s.logger.Error("failed to upgrade service", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Unable to upgrade this service right now. Please try again in a moment.", r.URL.Path)
		return
	}

	s.syncIngressRoutes(r.Context())

	s.writeJSON(w, http.StatusOK, rev)
}

func (s *Server) handleRollbackService(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "rollback")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	failedRevNum := 0
	if r.Body != nil {
		var req struct {
			Revision int `json:"revision"`
		}
		err := json.NewDecoder(r.Body).Decode(&req)
		if err != nil && !errors.Is(err, io.EOF) {
			s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request body", r.URL.Path)
			return
		}
		if req.Revision > 0 {
			failedRevNum = req.Revision
		}
	}

	rollbackCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	svc, err := mgr.ManualRollbackService(rollbackCtx, id, failedRevNum)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		if errors.Is(err, supervisor.ErrNoPriorRevision) {
			s.writeProblem(w, http.StatusNotFound, "Not Found", fmt.Sprintf("No prior revision found for service '%s'", id), r.URL.Path)
			return
		}
		s.logger.Error("failed to rollback service", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Unable to roll back this service right now. Please try again in a moment.", r.URL.Path)
		return
	}

	s.syncIngressRoutes(rollbackCtx)

	s.writeJSON(w, http.StatusOK, svc)
}

func (s *Server) handleSetServiceAutoStart(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	mgr := s.serviceMgr
	s.mu.RUnlock()

	if mgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Service manager is not initialized", r.URL.Path)
		return
	}

	id := extractServiceID(r, "autostart")
	if id == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Service ID missing in request path", r.URL.Path)
		return
	}

	var req struct {
		AutoStart bool `json:"auto_start"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	svc, err := mgr.SetServiceAutoStart(r.Context(), id, req.AutoStart)
	if err != nil {
		if errors.Is(err, supervisor.ErrServiceNotFound) {
			s.writeProblem(w, http.StatusNotFound, "Service Not Found", fmt.Sprintf("Service '%s' is not defined", id), r.URL.Path)
			return
		}
		s.logger.Error("failed to update service auto-start", "service", id, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Unable to update auto-start for this service right now. Please try again in a moment.", r.URL.Path)
		return
	}

	s.writeJSON(w, http.StatusOK, svc)
}
