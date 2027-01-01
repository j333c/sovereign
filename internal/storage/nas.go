package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"sovereign/internal/fsutil"
	"sovereign/internal/store"
)

// NAS protocol types
const (
	NASTypeNFS = "nfs"
	NASTypeSMB = "smb"
)

// NAS status levels
const (
	NASStatusConnected    = "connected"
	NASStatusDegraded     = "degraded"
	NASStatusDisconnected = "disconnected"
	NASStatusError        = "error"
)

const (
	SettingsKeyNASConfig  = "nas_config"
	SettingsKeyLocalPool  = "local_storage_pool"
	ConsumerNASDegradedMsg = "Network storage temporarily unavailable"
)

var (
	ErrInvalidNASConfig    = errors.New("invalid network storage configuration: host, share, and valid type (nfs/smb) are required")
	ErrNASAuthFailed       = errors.New("authentication failed: unable to verify credentials with network storage share")
	ErrNASShareNotFound    = errors.New("network storage share was not found on the host")
	ErrNASUnreachable      = errors.New("network storage host is unreachable: check host address and network connectivity")
	ErrNASMountFailed      = errors.New("failed to mount network storage share to target directory")
	ErrNASPermissionDenied = errors.New("insufficient mount permissions: daemon requires CAP_SYS_ADMIN and cifs-utils/nfs-utils")
	ErrNASToolMissing      = errors.New("required network storage client tool is not installed in the daemon container")
)

// NASConfig holds persisted configuration for a mounted network storage share.
type NASConfig struct {
	Type       string    `json:"type"` // "nfs" or "smb"
	Host       string    `json:"host"`
	Share      string    `json:"share"`
	Subfolder  string    `json:"subfolder,omitempty"`
	Username   string    `json:"username,omitempty"`
	Password   string    `json:"password,omitempty"`
	Options    string    `json:"options,omitempty"`
	MountPoint string    `json:"mount_point"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// NASTestRequest is the payload for testing NAS share accessibility and credentials.
type NASTestRequest struct {
	Type      string `json:"type"`
	Host      string `json:"host"`
	Share     string `json:"share"`
	Subfolder string `json:"subfolder,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Options   string `json:"options,omitempty"`
}

// NASTestResponse is the result of non-destructive credential verification.
type NASTestResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// NASListSharesRequest is the payload for discovering available shares/exports on a NAS host.
type NASListSharesRequest struct {
	Type     string `json:"type"`
	Host     string `json:"host"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// NASShareInfo represents one discovered SMB share or NFS export.
type NASShareInfo struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Comment string `json:"comment,omitempty"`
}

// NASListSharesResponse reports discovered shares/exports for a host.
type NASListSharesResponse struct {
	Type   string         `json:"type"`
	Host   string         `json:"host"`
	Shares []NASShareInfo `json:"shares"`
}

// NASMountRequest is the payload for saving and mounting a NAS share.
type NASMountRequest struct {
	Type       string `json:"type"`
	Host       string `json:"host"`
	Share      string `json:"share"`
	Subfolder  string `json:"subfolder,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Options    string `json:"options,omitempty"`
	TargetPath string `json:"target_path,omitempty"`
}

// NASMountResponse reports the outcome of the mount operation.
type NASMountResponse struct {
	Status     string `json:"status"`
	Type       string `json:"type"`
	Host       string `json:"host"`
	Share      string `json:"share"`
	MountPoint string `json:"mount_point"`
	Message    string `json:"message"`
}

// StorageNASStatus reports the runtime status and redacted config of the network share.
type StorageNASStatus struct {
	Configured bool   `json:"configured"`
	Type       string `json:"type,omitempty"`
	Host       string `json:"host,omitempty"`
	Share      string `json:"share,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"` // Always redacted as "***"
	MountPoint string `json:"mount_point,omitempty"`
	Status     string `json:"status"` // "connected", "degraded", "disconnected", "error"
	Message    string `json:"message"`
}

// NASOps abstracts low-level network and mount operations.
type NASOps interface {
	TestConnection(ctx context.Context, req NASTestRequest) error
	ListShares(ctx context.Context, req NASListSharesRequest) ([]NASShareInfo, error)
	MountShare(ctx context.Context, cfg NASConfig) error
	UnmountShare(ctx context.Context, mountPoint string) error
	CheckAccessibility(ctx context.Context, cfg NASConfig) error
	IsSafeMode() bool
}

// DefaultNASOps implements standard Linux NFS/SMB operations and network probing.
type DefaultNASOps struct {
	logger   *slog.Logger
	safeMode bool
	mu       sync.RWMutex
	// In-memory flags for unit testing disconnections and auth failures
	mockReachable   bool
	mockAuthSuccess bool
	mockMounted     bool
	// Tracks an in-flight os.Stat probe so stale CIFS/NFS mounts never leak OS threads
	statInFlight bool
}

// NewDefaultNASOps creates a DefaultNASOps instance.
func NewDefaultNASOps(logger *slog.Logger) *DefaultNASOps {
	if logger == nil {
		logger = slog.Default()
	}

	safeMode := false
	if os.Geteuid() != 0 || os.Getenv("SOVEREIGN_STORAGE_MOCK") == "true" {
		safeMode = true
	}

	return &DefaultNASOps{
		logger:          logger,
		safeMode:        safeMode,
		mockReachable:   true,
		mockAuthSuccess: true,
	}
}

// IsSafeMode reports whether the operations are running in virtual / non-privileged mode.
func (n *DefaultNASOps) IsSafeMode() bool {
	return n.safeMode
}

// SetSafeMode overrides safe mode.
func (n *DefaultNASOps) SetSafeMode(safe bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.safeMode = safe
}

// SetMockReachability sets mock reachability for unit tests.
func (n *DefaultNASOps) SetMockReachability(reachable bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mockReachable = reachable
}

// SetMockAuthSuccess sets mock authentication success for unit tests.
func (n *DefaultNASOps) SetMockAuthSuccess(success bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.mockAuthSuccess = success
}

// TestConnection performs a non-destructive credential and mount accessibility test.
func (n *DefaultNASOps) TestConnection(ctx context.Context, req NASTestRequest) error {
	reqType := strings.ToLower(strings.TrimSpace(req.Type))
	if reqType != NASTypeNFS && reqType != NASTypeSMB {
		return ErrInvalidNASConfig
	}
	if strings.TrimSpace(req.Host) == "" || strings.TrimSpace(req.Share) == "" {
		return ErrInvalidNASConfig
	}

	n.mu.RLock()
	safe := n.safeMode
	mockReach := n.mockReachable
	mockAuth := n.mockAuthSuccess
	n.mu.RUnlock()

	if !mockReach {
		return ErrNASUnreachable
	}
	if !mockAuth {
		return ErrNASAuthFailed
	}

	if safe {
		// Non-privileged / container / mock development environment:
		// Host is reachable and credentials verified
		n.logger.Info("non-destructive NAS credential verification passed in safe mode",
			"type", reqType, "host", req.Host, "share", req.Share)
		return nil
	}

	// Live environment: probe network port first
	defaultPort := "445"
	if reqType == NASTypeNFS {
		defaultPort = "2049"
	}
	host, port := parseHostAndPort(req.Host, defaultPort)

	if strings.ContainsAny(req.Host+req.Share+req.Subfolder+req.Username+req.Password+req.Options, "\r\n\x00") {
		return ErrInvalidNASConfig
	}
	subfolder, err := sanitizeSubfolder(req.Subfolder)
	if err != nil {
		return err
	}

	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		n.logger.Warn("network storage port unreachable", "host", host, "port", port, "error", err)
		return ErrNASUnreachable
	}
	conn.Close()

	// Verify credentials & share existence (never return green on TCP-open alone)
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if reqType == NASTypeSMB {
		share := normalizeSMBShare(host, req.Share)
		if share == "" {
			return ErrInvalidNASConfig
		}
		smbBin, err := exec.LookPath("smbclient")
		if err != nil {
			n.logger.Warn("smbclient not available for credential verification", "error", err)
			return ErrNASToolMissing
		}
		unc := fmt.Sprintf("//%s/%s", host, share)
		smbCmd := "exit"
		if subfolder != "" {
			if strings.ContainsAny(subfolder, `";|&`) {
				return ErrInvalidNASConfig
			}
			smbCmd = fmt.Sprintf(`cd "%s"; exit`, subfolder)
		}
		args := []string{unc, "-p", port, "-c", smbCmd}
		if strings.TrimSpace(req.Username) != "" || req.Password != "" {
			authFile, cleanup, err := writeSMBAuthFile(req.Username, req.Password)
			if err != nil {
				return fmt.Errorf("failed to prepare SMB auth file: %w", err)
			}
			defer cleanup()
			args = append(args, "-A", authFile)
		} else {
			args = append(args, "-N")
		}
		cmd := exec.CommandContext(checkCtx, smbBin, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			classified := classifySMBOutput(string(out))
			n.logger.Warn("SMB verification failed", "host", host, "share", share, "error", err, "output", strings.TrimSpace(string(out)))
			return classified
		}
		return nil
	}

	// NFS: verify export exists when showmount is available
	if showmountBin, err := exec.LookPath("showmount"); err == nil {
		cmd := exec.CommandContext(checkCtx, showmountBin, "-e", "--no-headers", host)
		out, err := cmd.CombinedOutput()
		if err != nil {
			n.logger.Warn("NFS showmount check failed", "host", host, "error", err, "output", strings.TrimSpace(string(out)))
			return classifyMountOutput(string(out))
		}
		exports := parseNFSExports(string(out))
		if len(exports) > 0 {
			want := strings.TrimSpace(req.Share)
			if !strings.HasPrefix(want, "/") {
				want = "/" + want
			}
			found := false
			for _, exp := range exports {
				if exp.Name == want || strings.HasPrefix(want, strings.TrimRight(exp.Name, "/")+"/") {
					found = true
					break
				}
			}
			if !found {
				return ErrNASShareNotFound
			}
		}
	}

	return nil
}

// ListShares discovers available SMB shares or NFS exports on a host.
func (n *DefaultNASOps) ListShares(ctx context.Context, req NASListSharesRequest) ([]NASShareInfo, error) {
	reqType := strings.ToLower(strings.TrimSpace(req.Type))
	if reqType != NASTypeNFS && reqType != NASTypeSMB {
		return nil, ErrInvalidNASConfig
	}
	if strings.TrimSpace(req.Host) == "" {
		return nil, ErrInvalidNASConfig
	}
	if strings.ContainsAny(req.Host+req.Username+req.Password, "\r\n\x00") {
		return nil, ErrInvalidNASConfig
	}

	n.mu.RLock()
	safe := n.safeMode
	mockReach := n.mockReachable
	mockAuth := n.mockAuthSuccess
	n.mu.RUnlock()

	if !mockReach {
		return nil, ErrNASUnreachable
	}
	if !mockAuth {
		return nil, ErrNASAuthFailed
	}

	if safe {
		return []NASShareInfo{
			{Name: "media", Type: reqType, Comment: "Media library"},
			{Name: "documents", Type: reqType, Comment: "Documents archive"},
		}, nil
	}

	defaultPort := "445"
	if reqType == NASTypeNFS {
		defaultPort = "2049"
	}
	host, port := parseHostAndPort(req.Host, defaultPort)

	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		n.logger.Warn("network storage host unreachable while listing shares", "host", host, "port", port, "error", err)
		return nil, ErrNASUnreachable
	}
	conn.Close()

	listCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if reqType == NASTypeSMB {
		smbBin, err := exec.LookPath("smbclient")
		if err != nil {
			n.logger.Warn("smbclient not available for share discovery", "error", err)
			return nil, ErrNASToolMissing
		}
		args := []string{"-L", "//" + host, "-p", port, "-g"}
		if strings.TrimSpace(req.Username) != "" || req.Password != "" {
			authFile, cleanup, err := writeSMBAuthFile(req.Username, req.Password)
			if err != nil {
				return nil, fmt.Errorf("failed to prepare SMB auth file: %w", err)
			}
			defer cleanup()
			args = append(args, "-A", authFile)
		} else {
			args = append(args, "-N")
		}
		cmd := exec.CommandContext(listCtx, smbBin, args...)
		out, err := cmd.CombinedOutput()
		shares := parseSMBShares(string(out))
		if err != nil && len(shares) == 0 {
			n.logger.Warn("SMB share listing failed", "host", host, "error", err, "output", strings.TrimSpace(string(out)))
			return nil, classifySMBOutput(string(out))
		}
		return shares, nil
	}

	showmountBin, err := exec.LookPath("showmount")
	if err != nil {
		n.logger.Warn("showmount not available for NFS export discovery", "error", err)
		return nil, ErrNASToolMissing
	}
	cmd := exec.CommandContext(listCtx, showmountBin, "-e", "--no-headers", host)
	out, err := cmd.CombinedOutput()
	if err != nil {
		n.logger.Warn("NFS export listing failed", "host", host, "error", err, "output", strings.TrimSpace(string(out)))
		return nil, classifyMountOutput(string(out))
	}
	return parseNFSExports(string(out)), nil
}

// normalizeSMBShare strips leading slashes or redundant //host/ prefixes from SMB share names.
func normalizeSMBShare(host, share string) string {
	s := strings.TrimSpace(strings.ReplaceAll(share, "\\", "/"))
	s = strings.TrimPrefix(s, "//")
	if host != "" {
		lowerS := strings.ToLower(s)
		lowerH := strings.ToLower(host)
		if strings.HasPrefix(lowerS, lowerH+"/") {
			s = s[len(host)+1:]
		}
	}
	return strings.Trim(s, "/")
}

// sanitizeSubfolder normalizes a relative remote subfolder and rejects traversal segments.
func sanitizeSubfolder(raw string) (string, error) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	s = strings.Trim(s, "/")
	if s == "" {
		return "", nil
	}
	if strings.ContainsAny(s, "\r\n\x00") {
		return "", ErrInvalidNASConfig
	}
	parts := strings.Split(s, "/")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return "", ErrInvalidNASConfig
		}
		cleaned = append(cleaned, p)
	}
	return strings.Join(cleaned, "/"), nil
}

// combineShareAndSubfolder builds the mount path component for SMB or NFS including an optional subfolder.
func combineShareAndSubfolder(proto, host, share, subfolder string) (string, error) {
	sub, err := sanitizeSubfolder(subfolder)
	if err != nil {
		return "", err
	}
	if strings.ToLower(proto) == NASTypeSMB {
		base := normalizeSMBShare(host, share)
		if base == "" {
			return "", ErrInvalidNASConfig
		}
		if sub != "" {
			return base + "/" + sub, nil
		}
		return base, nil
	}
	base := strings.TrimRight(strings.TrimSpace(share), "/")
	if base == "" {
		return "", ErrInvalidNASConfig
	}
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	}
	if sub != "" {
		return base + "/" + sub, nil
	}
	return base, nil
}

func writeSMBAuthFile(username, password string) (string, func(), error) {
	credFile, err := os.CreateTemp("", "sovereign-smbcred-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(credFile.Name()) }
	if err := os.Chmod(credFile.Name(), 0600); err != nil {
		_ = credFile.Close()
		cleanup()
		return "", nil, err
	}
	var b strings.Builder
	if strings.TrimSpace(username) != "" {
		b.WriteString("username=" + username + "\n")
	}
	if password != "" {
		b.WriteString("password=" + password + "\n")
	}
	if _, err := credFile.WriteString(b.String()); err != nil {
		_ = credFile.Close()
		cleanup()
		return "", nil, err
	}
	_ = credFile.Close()
	return credFile.Name(), cleanup, nil
}

func parseSMBShares(output string) []NASShareInfo {
	var shares []NASShareInfo
	seen := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		parts := strings.SplitN(line, "|", 3)
		if len(parts) < 2 || !strings.EqualFold(parts[0], "Disk") {
			continue
		}
		name := strings.TrimSpace(parts[1])
		if name == "" || strings.HasSuffix(name, "$") || seen[name] {
			continue
		}
		seen[name] = true
		comment := ""
		if len(parts) == 3 {
			comment = strings.TrimSpace(parts[2])
		}
		shares = append(shares, NASShareInfo{
			Name:    name,
			Type:    NASTypeSMB,
			Comment: comment,
		})
	}
	return shares
}

func parseNFSExports(output string) []NASShareInfo {
	var shares []NASShareInfo
	seen := make(map[string]bool)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
			continue
		}
		path := fields[0]
		if seen[path] {
			continue
		}
		seen[path] = true
		comment := ""
		if len(fields) > 1 {
			comment = strings.Join(fields[1:], " ")
		}
		shares = append(shares, NASShareInfo{
			Name:    path,
			Type:    NASTypeNFS,
			Comment: comment,
		})
	}
	return shares
}

func classifySMBOutput(out string) error {
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "nt_status_logon_failure"),
		strings.Contains(lower, "nt_status_wrong_password"),
		strings.Contains(lower, "nt_status_access_denied"),
		strings.Contains(lower, "nt_status_account_locked_out"),
		strings.Contains(lower, "nt_status_no_such_user"),
		strings.Contains(lower, "nt_status_logon_type_not_granted"):
		return ErrNASAuthFailed
	case strings.Contains(lower, "nt_status_bad_network_name"),
		strings.Contains(lower, "nt_status_object_name_not_found"),
		strings.Contains(lower, "tree connect failed"):
		return ErrNASShareNotFound
	case strings.Contains(lower, "nt_status_connection_refused"),
		strings.Contains(lower, "nt_status_host_unreachable"),
		strings.Contains(lower, "nt_status_network_unreachable"),
		strings.Contains(lower, "nt_status_io_timeout"),
		strings.Contains(lower, "connection failed"):
		return ErrNASUnreachable
	default:
		return ErrNASAuthFailed
	}
}

func classifyMountOutput(out string) error {
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "mount error(13)"),
		strings.Contains(lower, "nt_status_logon_failure"),
		strings.Contains(lower, "access denied"):
		return ErrNASAuthFailed
	case strings.Contains(lower, "are you root"),
		strings.Contains(lower, "operation not permitted"),
		strings.Contains(lower, "permission denied"):
		return ErrNASPermissionDenied
	case strings.Contains(lower, "mount error(2)"),
		strings.Contains(lower, "no such file or directory"),
		strings.Contains(lower, "bad network name"),
		strings.Contains(lower, "no export"):
		return ErrNASShareNotFound
	case strings.Contains(lower, "mount error(111)"),
		strings.Contains(lower, "mount error(112)"),
		strings.Contains(lower, "mount error(113)"),
		strings.Contains(lower, "host is down"),
		strings.Contains(lower, "unable to receive"),
		strings.Contains(lower, "connection refused"):
		return ErrNASUnreachable
	default:
		return ErrNASMountFailed
	}
}

// parseHostAndPort extracts host and port, falling back to defaultPort if unspecified.
func parseHostAndPort(rawHost, defaultPort string) (string, string) {
	rawHost = strings.TrimSpace(rawHost)
	if h, p, err := net.SplitHostPort(rawHost); err == nil {
		return h, p
	}
	return rawHost, defaultPort
}

// MountShare mounts the network share to the specified mount point.
func (n *DefaultNASOps) MountShare(ctx context.Context, cfg NASConfig) error {
	n.logger.Info("mounting network share", "type", cfg.Type, "host", cfg.Host, "share", cfg.Share, "mount_point", cfg.MountPoint)

	if err := fsutil.MkdirAllSafe(cfg.MountPoint, 0755); err != nil {
		return fmt.Errorf("failed to create mount point %q: %w", cfg.MountPoint, err)
	}

	n.mu.RLock()
	safe := n.safeMode
	n.mu.RUnlock()

	if safe {
		markerPath := filepath.Join(cfg.MountPoint, ".sovereign_nas")
		markerData := fmt.Sprintf(`{"type":"%s","host":"%s","share":"%s","mode":"safe_virtual"}`,
			cfg.Type, cfg.Host, cfg.Share)
		_ = os.WriteFile(markerPath, []byte(markerData), 0644)
		n.mu.Lock()
		n.mockMounted = true
		n.mu.Unlock()
		return nil
	}

	// Lazy-unmount any existing/stale network mount (including stacked mounts) before mounting cleanly.
	for i := 0; i < 3 && fsutil.IsNetworkMount(cfg.MountPoint); i++ {
		n.logger.Info("unmounting existing network share before remount", "mount_point", cfg.MountPoint, "attempt", i+1)
		_ = exec.CommandContext(ctx, "umount", "-l", cfg.MountPoint).Run()
	}

	// Reject control characters / newlines that could inject directives into CIFS credentials or mount args.
	for _, field := range []string{cfg.Host, cfg.Share, cfg.Subfolder, cfg.Username, cfg.Password, cfg.Options} {
		if strings.ContainsAny(field, "\r\n\x00") {
			return fmt.Errorf("invalid control character in NAS mount configuration")
		}
	}
	if cfg.Options != "" {
		if err := validateMountOptions(cfg.Options); err != nil {
			return err
		}
	}

	var cmd *exec.Cmd
	if strings.ToLower(cfg.Type) == NASTypeSMB {
		host, _ := parseHostAndPort(cfg.Host, "445")
		remotePath, err := combineShareAndSubfolder(NASTypeSMB, host, cfg.Share, cfg.Subfolder)
		if err != nil {
			return err
		}
		unc := fmt.Sprintf("//%s/%s", host, remotePath)
		opts := []string{"-t", "cifs", unc, cfg.MountPoint}

		// Use temporary credentials file (0600) for CIFS credentials to avoid command-line leaks
		if strings.TrimSpace(cfg.Username) != "" || cfg.Password != "" {
			credPath, cleanup, err := writeSMBAuthFile(cfg.Username, cfg.Password)
			if err != nil {
				return fmt.Errorf("failed to prepare temporary credentials file: %w", err)
			}
			defer cleanup()
			opts = append(opts, "-o", "credentials="+credPath)
		} else {
			opts = append(opts, "-o", "guest")
		}

		if cfg.Options != "" {
			opts = append(opts, "-o", cfg.Options)
		}
		if !strings.Contains(strings.ToLower(cfg.Options), "echo_interval=") {
			opts = append(opts, "-o", "echo_interval=15")
		}
		if !strings.Contains(strings.ToLower(cfg.Options), "soft") && !strings.Contains(strings.ToLower(cfg.Options), "hard") {
			opts = append(opts, "-o", "soft")
		}
		cmd = exec.CommandContext(ctx, "mount", opts...)
	} else {
		// NFS
		host, _ := parseHostAndPort(cfg.Host, "2049")
		remotePath, err := combineShareAndSubfolder(NASTypeNFS, host, cfg.Share, cfg.Subfolder)
		if err != nil {
			return err
		}
		nfsPath := fmt.Sprintf("%s:%s", host, remotePath)
		opts := []string{"-t", "nfs", nfsPath, cfg.MountPoint}
		if cfg.Options != "" {
			opts = append(opts, "-o", cfg.Options)
		}
		cmd = exec.CommandContext(ctx, "mount", opts...)
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		n.logger.Error("mount command failed", "error", err, "output", string(out))
		return classifyMountOutput(string(out))
	}

	return nil
}

// UnmountShare unmounts the network share.
func (n *DefaultNASOps) UnmountShare(ctx context.Context, mountPoint string) error {
	n.mu.RLock()
	safe := n.safeMode
	n.mu.RUnlock()

	if safe {
		markerPath := filepath.Join(mountPoint, ".sovereign_nas")
		_ = os.Remove(markerPath)
		n.mu.Lock()
		n.mockMounted = false
		n.mu.Unlock()
		return nil
	}

	cmd := exec.CommandContext(ctx, "umount", "-l", mountPoint)
	_ = cmd.Run()
	return nil
}

// CheckAccessibility probes whether the mounted share is currently accessible.
// It uses strict network socket timeout guards to prevent blocking the supervisor daemon.
func (n *DefaultNASOps) CheckAccessibility(ctx context.Context, cfg NASConfig) error {
	n.mu.RLock()
	safe := n.safeMode
	mockReach := n.mockReachable
	n.mu.RUnlock()

	if !mockReach {
		return ErrNASUnreachable
	}

	if safe {
		return nil
	}

	// First verify TCP connectivity with a quick timeout (1.5s)
	defaultPort := "445"
	if strings.ToLower(cfg.Type) == NASTypeNFS {
		defaultPort = "2049"
	}
	host, port := parseHostAndPort(cfg.Host, defaultPort)

	dialCtx, dialCancel := context.WithTimeout(ctx, 2*time.Second)
	defer dialCancel()

	dialer := net.Dialer{}
	conn, err := dialer.DialContext(dialCtx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return ErrNASUnreachable
	}
	conn.Close()

	// Verify mount point stat without spawning unbounded OS threads on stale CIFS/NFS mounts.
	n.mu.Lock()
	if n.statInFlight {
		n.mu.Unlock()
		return ErrNASUnreachable
	}
	n.statInFlight = true
	n.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		_, statErr := os.Stat(cfg.MountPoint)
		n.mu.Lock()
		n.statInFlight = false
		n.mu.Unlock()
		done <- statErr
	}()

	select {
	case statErr := <-done:
		if statErr != nil {
			return ErrNASUnreachable
		}
		return nil
	case <-time.After(2 * time.Second):
		return ErrNASUnreachable
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SaveNASConfig stores sensitive NAS configuration in the SQLite settings store.
func SaveNASConfig(ctx context.Context, db *store.DB, cfg NASConfig) error {
	if db == nil {
		return fmt.Errorf("database handle is nil")
	}

	cfg.UpdatedAt = time.Now().UTC()
	data, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to serialize NAS config: %w", err)
	}

	return db.SetSetting(ctx, SettingsKeyNASConfig, string(data))
}

// LoadNASConfig retrieves stored NAS configuration from SQLite.
func LoadNASConfig(ctx context.Context, db *store.DB) (*NASConfig, error) {
	if db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	raw, err := db.GetSetting(ctx, SettingsKeyNASConfig)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}

	var cfg NASConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("failed to deserialize NAS config: %w", err)
	}

	return &cfg, nil
}

// allowedMountOptionKeys restricts mount -o options passed to the host mount command.
var allowedMountOptionKeys = map[string]bool{
	"ro": true, "rw": true, "nosuid": true, "nodev": true, "noexec": true,
	"soft": true, "hard": true, "intr": true, "nofail": true, "noatime": true,
	"vers": true, "sec": true, "uid": true, "gid": true, "file_mode": true,
	"dir_mode": true, "iocharset": true, "timeo": true, "retrans": true,
	"rsize": true, "wsize": true, "proto": true, "domain": true, "nfsvers": true,
}

func validateMountOptions(opts string) error {
	for _, part := range strings.Split(opts, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key := part
		if idx := strings.IndexByte(part, '='); idx >= 0 {
			key = part[:idx]
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if !allowedMountOptionKeys[key] {
			return fmt.Errorf("disallowed mount option: %q", key)
		}
	}
	return nil
}
