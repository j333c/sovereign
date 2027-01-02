package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sovereign/internal/auth"
	"sovereign/internal/supervisor"
	"strings"
)

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	authMgr := s.authMgr
	dbHandle := s.db
	s.mu.RUnlock()

	if authMgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Auth manager is not initialized", r.URL.Path)
		return
	}

	configured, err := authMgr.IsConfigured(r.Context())
	if err != nil {
		s.logger.Error("failed to check setup status", "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Failed to check setup configuration status", r.URL.Path)
		return
	}

	res := map[string]any{
		"is_configured": configured,
	}
	if configured && dbHandle != nil {
		if lang, err := dbHandle.GetSetting(r.Context(), "language"); err == nil && lang != "" {
			res["language"] = lang
		}
	}

	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	authMgr := s.authMgr
	s.mu.RUnlock()

	if authMgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Auth manager is not initialized", r.URL.Path)
		return
	}

	var req auth.SetupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	sess, err := authMgr.CompleteSetup(r.Context(), req)
	if err != nil {
		if errors.Is(err, auth.ErrAlreadyConfigured) {
			s.writeProblem(w, http.StatusConflict, "Already Configured", "Appliance first-run setup has already been completed", r.URL.Path)
			return
		}
		if errors.Is(err, auth.ErrPasswordTooShort) || errors.Is(err, auth.ErrInvalidEmail) {
			s.logger.Warn("setup validation error", "error", err)
			msg := "Please check your email address and password and try again."
			if errors.Is(err, auth.ErrPasswordTooShort) {
				msg = "Please choose a longer password and try again."
			} else if errors.Is(err, auth.ErrInvalidEmail) {
				msg = "Please enter a valid email address."
			}
			s.writeProblem(w, http.StatusBadRequest, "Validation Error", msg, r.URL.Path)
			return
		}
		s.logger.Error("setup completion failed", "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Setup Failed", "Failed to complete appliance setup", r.URL.Path)
		return
	}

	authMgr.SetSessionCookie(w, sess.Token)

	// Automatically activate services selected during first-run setup in the background.
	if len(req.Features) > 0 {
		s.mu.RLock()
		mgr := s.serviceMgr
		s.mu.RUnlock()
		if mgr != nil {
			selected := mapFeaturesToServices(req.Features)
			if len(selected) > 0 {
				s.startBackgroundTask(func(ctx context.Context) {
					for _, svcID := range selected {
						if ctx.Err() != nil {
							return
						}
						s.logger.Info("activating feature service selected during setup", "service", svcID)
						if _, actErr := mgr.ActivateService(ctx, svcID); actErr != nil {
							if ctx.Err() != nil {
								return
							}
							s.logger.Warn("failed to auto-activate service after setup", "service", svcID, "error", actErr)
							continue
						}
						if ctx.Err() != nil {
							return
						}
						_ = s.syncIngressRoutes(ctx)
					}
				})
			}
		}
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"is_configured": true,
		"session":       sess,
	})
}

func mapFeaturesToServices(features []string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, f := range features {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case "video":
			add("jellyfin")
		case "audio":
			add("navidrome")
			add("audiobookshelf")
		case "dms":
			add("paperless")
		case "ai":
			add("llama")
			add("openwebui")
		}
	}
	return out
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	authMgr := s.authMgr
	s.mu.RUnlock()

	if authMgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Auth manager is not initialized", r.URL.Path)
		return
	}

	var req auth.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	sess, err := authMgr.Authenticate(r.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			s.writeProblem(w, http.StatusUnauthorized, "Unauthorized", "Invalid username or password", r.URL.Path)
			return
		}
		s.logger.Error("login authentication failed", "username", req.Username, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Authentication Error", "Authentication failed", r.URL.Path)
		return
	}

	authMgr.SetSessionCookie(w, sess.Token)
	s.writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"session": sess,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	authMgr := s.authMgr
	s.mu.RUnlock()

	if authMgr != nil {
		if sess, err := authMgr.GetSessionFromRequest(r); err == nil && sess != nil {
			_ = authMgr.RevokeSession(r.Context(), sess.Token)
		}
		authMgr.ClearSessionCookie(w)
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "Logged out successfully",
	})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	authMgr := s.authMgr
	s.mu.RUnlock()

	if authMgr == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Auth manager is not initialized", r.URL.Path)
		return
	}

	sess, err := authMgr.GetSessionFromRequest(r)
	if err != nil || sess == nil {
		s.writeProblem(w, http.StatusUnauthorized, "Unauthorized", "No active session", r.URL.Path)
		return
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"session":       sess,
	})
}

var nfdToNFCReplacer = strings.NewReplacer(
	"a\u0308", "ä",
	"e\u0301", "é",
	"o\u0308", "ö",
	"u\u0308", "ü",
	"c\u0327", "ç",
)

func normalizeConfirmationToken(token string) string {
	lowered := strings.TrimSpace(strings.ToLower(token))
	return nfdToNFCReplacer.Replace(lowered)
}

func isValidPreviewConfirmationToken(token string) bool {
	normalized := normalizeConfirmationToken(token)
	switch normalized {
	case "preview", "vorschau", "preliminar", "vista previa", "aperçu", "apercu":
		return true
	default:
		return false
	}
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	dbHandle := s.db
	s.mu.RUnlock()

	if dbHandle == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Database is not initialized", r.URL.Path)
		return
	}

	ctx := r.Context()
	lang, _ := dbHandle.GetSetting(ctx, "language")
	email, _ := dbHandle.GetSetting(ctx, "admin_email")
	hostname, _ := dbHandle.GetSetting(ctx, "hostname")
	features, _ := dbHandle.GetSetting(ctx, "features")
	updateChannel, _ := dbHandle.GetSetting(ctx, "update_channel")
	if updateChannel == "" {
		updateChannel = supervisor.ChannelStable
	}
	gpuJellyfin, _ := dbHandle.GetSetting(ctx, "gpu_jellyfin_device")
	gpuLlama, _ := dbHandle.GetSetting(ctx, "gpu_llama_device")
	gpuTranscode, _ := dbHandle.GetSetting(ctx, "gpu_transcode_device")

	s.writeJSON(w, http.StatusOK, map[string]any{
		"language":             lang,
		"admin_email":          email,
		"hostname":             hostname,
		"features":             features,
		"update_channel":       updateChannel,
		"gpu_jellyfin_device":  gpuJellyfin,
		"gpu_llama_device":     gpuLlama,
		"gpu_transcode_device": gpuTranscode,
	})
}

var allowedUserSettings = map[string]bool{
	"language":             true,
	"admin_email":          true,
	"hostname":             true,
	"features":             true,
	"update_channel":       true,
	"gpu_jellyfin_device":  true,
	"gpu_llama_device":     true,
	"gpu_transcode_device": true,
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	dbHandle := s.db
	updateEngine := s.updateEngine
	s.mu.RUnlock()

	if dbHandle == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Database is not initialized", r.URL.Path)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var payload map[string]string
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	// Strict allowlist prevents overwriting internal keys (setup_completed, secret_encryption_key, etc.).
	toPersist := make(map[string]string, len(payload))
	for k, v := range payload {
		if k == "confirmation" {
			continue
		}
		if !allowedUserSettings[k] {
			s.writeProblem(w, http.StatusBadRequest, "Invalid Setting", "Unsupported or protected setting key: "+k, r.URL.Path)
			return
		}
		toPersist[k] = v
	}

	newChannel, hasChannel := toPersist["update_channel"]
	if hasChannel {
		newChannel = strings.TrimSpace(strings.ToLower(newChannel))
		if newChannel != supervisor.ChannelStable &&
			newChannel != supervisor.ChannelSecurityOnly &&
			newChannel != supervisor.ChannelPreview {
			s.writeProblem(w, http.StatusBadRequest, "Invalid Channel", "Update channel must be stable, security-only, or preview", r.URL.Path)
			return
		}

		if newChannel == supervisor.ChannelPreview {
			confirmation := payload["confirmation"]
			if strings.TrimSpace(confirmation) == "" {
				confirmation = r.Header.Get("X-Confirmation-Token")
			}
			if strings.TrimSpace(confirmation) == "" {
				confirmation = r.URL.Query().Get("confirmation")
			}
			if !isValidPreviewConfirmationToken(confirmation) {
				s.writeProblem(w, http.StatusBadRequest, "Preview Confirmation Required", "Changing to the preview release channel requires typing confirmation 'PREVIEW'.", r.URL.Path)
				return
			}
		}

		toPersist["update_channel"] = newChannel
	}

	for _, gpuKey := range []string{"gpu_jellyfin_device", "gpu_llama_device", "gpu_transcode_device"} {
		if rawVal, ok := toPersist[gpuKey]; ok {
			if !supervisor.ValidateGPUDeviceOverride(rawVal) {
				s.writeProblem(w, http.StatusBadRequest, "Invalid GPU Device", "GPU device assignment must be empty, 'auto', or a valid /dev/dri/renderD* or /dev/nvidia* path.", r.URL.Path)
				return
			}
			v := strings.TrimSpace(rawVal)
			if strings.EqualFold(v, "auto") {
				v = ""
			}
			toPersist[gpuKey] = v
		}
	}

	ctx := r.Context()
	for k, v := range toPersist {
		if err := dbHandle.SetSetting(ctx, k, v); err != nil {
			s.logger.Error("failed to set setting", "key", k, "error", err)
			s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Failed to update setting", r.URL.Path)
			return
		}
	}

	// Only update in-memory engine state after SQLite persistence succeeds.
	if hasChannel && updateEngine != nil {
		updateEngine.SetChannel(newChannel)
	}

	// Keep Paperless-ngx OCR & AI suggestion output language aligned when Sovereign's language changes.
	if _, langChanged := toPersist["language"]; langChanged {
		s.mu.RLock()
		mgr := s.serviceMgr
		s.mu.RUnlock()
		if mgr != nil {
			if st, sErr := mgr.GetService(ctx, supervisor.ServicePaperless); sErr == nil && st != nil && (st.Status == supervisor.StatusRunning || st.Status == supervisor.StatusStarting) {
				_ = s.startBackgroundTask(func(bgCtx context.Context) {
					if _, rErr := mgr.RestartService(bgCtx, supervisor.ServicePaperless); rErr != nil {
						s.logger.Warn("failed to sync paperless language setting", "error", rErr)
					}
				})
			}
		}
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
	})
}
