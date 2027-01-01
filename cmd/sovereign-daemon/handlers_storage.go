package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sovereign/internal/storage"
	"strings"
)

func (s *Server) handleStorageDisks(w http.ResponseWriter, r *http.Request) {

	s.mu.RLock()
	storageEng := s.storageEngine
	s.mu.RUnlock()

	if storageEng == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Storage engine is not initialized", r.URL.Path)
		return
	}

	disks, err := storageEng.ListAvailableDisks(r.Context())
	if err != nil {
		s.logger.Error("failed to list available disks", "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Storage Error", "Failed to enumerate block devices", r.URL.Path)
		return
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"disks": disks,
	})
}

func (s *Server) handleStorageInitialize(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	storageEng := s.storageEngine
	s.mu.RUnlock()

	if storageEng == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Storage engine is not initialized", r.URL.Path)
		return
	}

	var req struct {
		Device string `json:"device"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	if strings.TrimSpace(req.Device) == "" {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Device", "Device path cannot be empty", r.URL.Path)
		return
	}

	res, err := storageEng.InitializeStorage(r.Context(), req.Device)
	if err != nil {
		if errors.Is(err, storage.ErrInvalidDevice) ||
			errors.Is(err, storage.ErrSystemDeviceProtected) ||
			errors.Is(err, storage.ErrDeviceInUse) {
			s.logger.Warn("rejected storage device initialization", "device", req.Device, "error", err)
			msg := "The selected drive cannot be used for storage."
			if errors.Is(err, storage.ErrSystemDeviceProtected) {
				msg = "This drive holds system files and cannot be formatted."
			} else if errors.Is(err, storage.ErrDeviceInUse) {
				msg = "This drive is currently in use. Unmount it before trying again."
			}
			s.writeProblem(w, http.StatusBadRequest, "Invalid Device", msg, r.URL.Path)
			return
		}
		s.logger.Error("storage initialization failed", "device", req.Device, "error", err)
		s.writeProblem(w, http.StatusInternalServerError, "Storage Initialization Failed", "Failed to format and mount storage pool", r.URL.Path)
		return
	}

	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) writeNASProblem(w http.ResponseWriter, r *http.Request, title string, err error) {
	switch {
	case errors.Is(err, storage.ErrNASUnreachable):
		s.writeProblem(w, http.StatusBadRequest, title, "Network storage host is unreachable. Please check the host address and network connection.", r.URL.Path)
	case errors.Is(err, storage.ErrNASAuthFailed):
		s.writeProblem(w, http.StatusBadRequest, title, "Sign-in to the network share failed. Please verify the username and password.", r.URL.Path)
	case errors.Is(err, storage.ErrNASShareNotFound):
		s.writeProblem(w, http.StatusNotFound, title, "The requested share was not found on this host. Use Browse Shares to pick an available share.", r.URL.Path)
	case errors.Is(err, storage.ErrInvalidNASConfig):
		s.writeProblem(w, http.StatusBadRequest, title, "Please provide a valid protocol (SMB or NFS), host address, and share name.", r.URL.Path)
	case errors.Is(err, storage.ErrNASPermissionDenied):
		s.writeProblem(w, http.StatusInternalServerError, title, "The appliance does not have permission to mount network shares. Ensure the daemon container runs with SYS_ADMIN capability.", r.URL.Path)
	case errors.Is(err, storage.ErrNASToolMissing):
		s.writeProblem(w, http.StatusNotImplemented, title, "Required network storage client tools (smbclient/cifs-utils/nfs-utils) are missing in the daemon image.", r.URL.Path)
	default:
		s.writeProblem(w, http.StatusInternalServerError, title, "Unable to complete the network storage operation. Please check the share settings and server logs.", r.URL.Path)
	}
}

func (s *Server) handleStorageNASTest(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	storageEng := s.storageEngine
	s.mu.RUnlock()

	if storageEng == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Storage engine is not initialized", r.URL.Path)
		return
	}

	var req storage.NASTestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	res, err := storageEng.TestNAS(r.Context(), req)
	if err != nil {
		s.logger.Warn("NAS test connection failed", "host", req.Host, "share", req.Share, "error", err)
		s.writeNASProblem(w, r, "NAS Connection Failed", err)
		return
	}

	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStorageNASShares(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	storageEng := s.storageEngine
	s.mu.RUnlock()

	if storageEng == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Storage engine is not initialized", r.URL.Path)
		return
	}

	var req storage.NASListSharesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	res, err := storageEng.ListNASShares(r.Context(), req)
	if err != nil {
		s.logger.Warn("NAS share discovery failed", "host", req.Host, "type", req.Type, "error", err)
		s.writeNASProblem(w, r, "Share Discovery Failed", err)
		return
	}

	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStorageNASMount(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	storageEng := s.storageEngine
	s.mu.RUnlock()

	if storageEng == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Storage engine is not initialized", r.URL.Path)
		return
	}

	var req storage.NASMountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Malformed JSON request payload", r.URL.Path)
		return
	}

	res, err := storageEng.MountNAS(r.Context(), req)
	if err != nil {
		s.logger.Error("NAS mount failed", "host", req.Host, "share", req.Share, "error", err)
		s.writeNASProblem(w, r, "Mount Failed", err)
		return
	}

	s.writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStorageStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	storageEng := s.storageEngine
	s.mu.RUnlock()

	if storageEng == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Storage engine is not initialized", r.URL.Path)
		return
	}

	status := storageEng.GetStorageStatus(r.Context())
	s.writeJSON(w, http.StatusOK, status)
}

// handleDropUpload handles multipart file uploads to /api/v1/drop/upload.
// Streams file into atomic staging path, validates magic bytes, moves to /data/media/:category,
// triggers library refresh within 5s, and returns 200 with metadata.
func (s *Server) handleDropUpload(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	engine := s.dropzoneEngine
	s.mu.RUnlock()

	if engine == nil {
		s.writeProblem(w, http.StatusInternalServerError, "Internal Server Error", "Dropzone engine is not initialized", r.URL.Path)
		return
	}

	// Pre-flight Content-Length inspection: verify available capacity (upload size + 1.0 GB safety buffer)
	if r.ContentLength > 0 {
		if err := engine.CheckCapacity(r.ContentLength); err != nil {
			if errors.Is(err, storage.ErrInsufficientStorage) {
				s.writeProblemWithType(w, "https://sovereign.local/errors/insufficient-storage", http.StatusInsufficientStorage, "Insufficient Storage", "Target storage pool has insufficient space for this upload (1.0 GB safety buffer required).", r.URL.Path)
				return
			}
			s.logger.Error("failed to check dropzone storage capacity", "error", err)
			s.writeProblem(w, http.StatusInternalServerError, "Storage Check Failed", "Failed to check available storage capacity.", r.URL.Path)
			return
		}
	}

	mr, err := r.MultipartReader()
	if err != nil {
		s.logger.Warn("failed to parse multipart drop upload", "error", err)
		s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Unable to read the uploaded file. Please try selecting it again.", r.URL.Path)
		return
	}

	category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	if category == "" {
		category = strings.ToLower(strings.TrimSpace(r.Header.Get("X-Media-Category")))
	}

	var uploadedItem *storage.DropHistoryItem
	var uploadErr error
	var fileProcessed bool

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(r.Context().Err(), context.Canceled) {
				s.writeProblem(w, 499, "Upload Aborted", "Client closed connection during upload stream", r.URL.Path)
				return
			}
			s.logger.Warn("failed reading multipart upload part", "error", err)
			s.writeProblem(w, http.StatusBadRequest, "Invalid Request", "Unable to read part of the uploaded file. Please try again.", r.URL.Path)
			return
		}

		formName := part.FormName()
		if formName == "category" {
			catBytes, _ := io.ReadAll(io.LimitReader(part, 128))
			_ = part.Close()
			category = strings.ToLower(strings.TrimSpace(string(catBytes)))
			continue
		}

		if formName == "file" {
			filename := part.FileName()
			if category == "" || !storage.IsValidCategory(category) {
				_ = part.Close()
				s.writeProblem(w, http.StatusBadRequest, "Invalid Category", "Category must be one of: movies, tv, music, audiobooks, documents", r.URL.Path)
				return
			}

			fileProcessed = true
			uploadedItem, uploadErr = engine.HandleUploadStream(r.Context(), category, filename, part)
			_ = part.Close()
			break
		}
		_ = part.Close()
	}

	if !fileProcessed {
		s.writeProblem(w, http.StatusBadRequest, "Missing File", "Multipart field 'file' is required", r.URL.Path)
		return
	}

	if uploadErr != nil {
		if errors.Is(uploadErr, storage.ErrInsufficientStorage) {
			s.writeProblemWithType(w, "https://sovereign.local/errors/insufficient-storage", http.StatusInsufficientStorage, "Insufficient Storage", "Target storage pool has insufficient space for this upload (1.0 GB safety buffer required).", r.URL.Path)
			return
		}
		if errors.Is(uploadErr, storage.ErrInvalidCategory) {
			s.writeProblem(w, http.StatusBadRequest, "Invalid Category", "Category must be one of: movies, tv, music, audiobooks, documents", r.URL.Path)
			return
		}
		if category == storage.CategoryDocuments && (errors.Is(uploadErr, storage.ErrInvalidMedia) || errors.Is(uploadErr, storage.ErrCategoryMismatch)) {
			s.writeProblem(w, http.StatusBadRequest, "Invalid Document Format", "Only document files (.pdf, .png, .jpg, .jpeg, .tiff, .tif) are accepted.", r.URL.Path)
			return
		}
		if errors.Is(uploadErr, storage.ErrInvalidMedia) {
			s.writeProblem(w, http.StatusUnprocessableEntity, "Invalid Media Format", "Only media files are accepted. Please upload video or audio files.", r.URL.Path)
			return
		}
		if errors.Is(uploadErr, storage.ErrCategoryMismatch) {
			s.writeProblem(w, http.StatusUnprocessableEntity, "Category Mismatch", "The uploaded file format does not match the selected category.", r.URL.Path)
			return
		}
		if errors.Is(uploadErr, storage.ErrEmptyFile) {
			s.writeProblem(w, http.StatusUnprocessableEntity, "Empty File", "The uploaded file is empty.", r.URL.Path)
			return
		}
		if errors.Is(uploadErr, context.Canceled) || errors.Is(uploadErr, storage.ErrStagingAborted) || errors.Is(r.Context().Err(), context.Canceled) {
			s.writeProblem(w, 499, "Upload Aborted", "Client closed connection during upload stream", r.URL.Path)
			return
		}
		s.logger.Error("dropzone upload processing failed", "category", category, "error", uploadErr)
		s.writeProblem(w, http.StatusInternalServerError, "Upload Failed", "An error occurred while processing the media upload.", r.URL.Path)
		return
	}

	if category == storage.CategoryDocuments && uploadedItem != nil {
		s.BroadcastEvent("dms.document_ingested", map[string]any{
			"id":           uploadedItem.ID,
			"filename":     uploadedItem.Filename,
			"path":         uploadedItem.Path,
			"size":         uploadedItem.Size,
			"content_type": uploadedItem.ContentType,
			"source":       "dropzone",
		})
	}

	s.writeJSON(w, http.StatusOK, uploadedItem)
}

// handleDropHistory returns recent ingestion and promotion history.
func (s *Server) handleDropHistory(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	engine := s.dropzoneEngine
	s.mu.RUnlock()

	if engine == nil {
		s.writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}

	items := engine.GetHistory()
	if items == nil {
		items = []storage.DropHistoryItem{}
	}

	s.writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}
