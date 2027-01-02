package supervisor

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"sovereign/internal/fsutil"
)

// ContainerSpec defines the deployment parameters for a managed container spoke.
type ContainerSpec struct {
	Name                   string            `yaml:"name"`
	Image                  string            `yaml:"image"`
	MemoryLimitBytes       int64             `yaml:"mem_limit_bytes"`
	MemoryReservationBytes int64             `yaml:"mem_reservation_bytes"`
	Ports                  map[int]int       `yaml:"ports"` // hostPort: containerPort
	UDPPorts               map[int]int       `yaml:"udp_ports,omitempty"`
	Devices                []string          `yaml:"devices,omitempty"`
	Volumes                []string          `yaml:"volumes"` // hostPath:containerPath[:ro]
	Networks               []string          `yaml:"networks"`
	Env                    map[string]string `yaml:"environment,omitempty"`
	Command                []string          `yaml:"command,omitempty"`
}

// ContainerInfo describes the runtime status of a container instance.
type ContainerInfo struct {
	ID           string
	Name         string
	Image        string
	Running      bool
	Status       string
	HealthStatus string // Docker HEALTHCHECK status: "", "starting", "healthy", "unhealthy"
	Spec         ContainerSpec
}

// RuntimeEngine defines container engine operations for on-demand lifecycle management.
type RuntimeEngine interface {
	PullImage(ctx context.Context, image string, progressCb func(percent float64, status string)) error
	IsImagePresent(ctx context.Context, image string) (bool, error)
	StartContainer(ctx context.Context, spec ContainerSpec) error
	StopContainer(ctx context.Context, name string) error
	RestartContainer(ctx context.Context, name string) error
	InspectContainer(ctx context.Context, name string) (*ContainerInfo, error)
	ProbeHealth(ctx context.Context, name string) (bool, error)
}

// ImageBuilder is an optional RuntimeEngine capability for building local add-on images (e.g., sovereign-ripper).
type ImageBuilder interface {
	BuildImage(ctx context.Context, tag, dockerfilePath string, progressCb func(percent float64, status string)) error
}

// ContainerExecutor is an optional RuntimeEngine capability for executing commands inside a running spoke container.
type ContainerExecutor interface {
	ExecInContainer(ctx context.Context, name string, cmd []string) (stdout, stderr string, err error)
}

// ContainerStatsProvider is an optional RuntimeEngine capability for reading live container memory usage.
type ContainerStatsProvider interface {
	ContainerMemoryUsage(ctx context.Context, name string) (int64, error)
}

func containerName(name string) string {
	if strings.HasPrefix(name, "sovereign-") {
		return name
	}
	return "sovereign-" + name
}

// DockerEngine connects to the local Docker socket via Unix domain socket HTTP.
type DockerEngine struct {
	socketPath string
	client     *http.Client
	logger     *slog.Logger
}

// NewDockerEngine initializes a DockerEngine interacting with /var/run/docker.sock.
func NewDockerEngine(socketPath string, logger *slog.Logger) *DockerEngine {
	if socketPath == "" {
		socketPath = "/var/run/docker.sock"
	}
	if logger == nil {
		logger = slog.Default()
	}

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
		},
		Timeout: 300 * time.Second, // Long timeout for large image pulls
	}

	return &DockerEngine{
		socketPath: socketPath,
		client:     client,
		logger:     logger,
	}
}

// BuildImage builds a local Docker image from a single Dockerfile using the Docker Engine /build API.
func (d *DockerEngine) BuildImage(ctx context.Context, tag, dockerfilePath string, progressCb func(percent float64, status string)) error {
	dfBytes, err := os.ReadFile(dockerfilePath)
	if err != nil {
		return fmt.Errorf("failed to read Dockerfile %q: %w", dockerfilePath, err)
	}
	dfName := filepath.Base(dockerfilePath)

	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	hdr := &tar.Header{
		Name: dfName,
		Mode: 0644,
		Size: int64(len(dfBytes)),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("failed to write tar header: %w", err)
	}
	if _, err := tw.Write(dfBytes); err != nil {
		return fmt.Errorf("failed to write Dockerfile to build context: %w", err)
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("failed to finalize build context archive: %w", err)
	}

	buildURL := fmt.Sprintf("http://docker/build?t=%s&dockerfile=%s&rm=true",
		url.QueryEscape(tag), url.QueryEscape(dfName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, buildURL, &tarBuf)
	if err != nil {
		return fmt.Errorf("failed to create build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-tar")

	// Builds can take several minutes on first install (apt packages / image layers).
	buildClient := &http.Client{
		Transport: d.client.Transport,
		Timeout:   15 * time.Minute,
	}
	resp, err := buildClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to connect to docker daemon for build: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("docker build failed with status %d: %s", resp.StatusCode, string(body))
	}

	if progressCb != nil {
		progressCb(5, "Building add-on image")
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	pct := 10.0
	for scanner.Scan() {
		var msg struct {
			Stream      string `json:"stream"`
			Error       string `json:"error"`
			ErrorDetail struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			continue
		}
		if msg.Error != "" {
			return fmt.Errorf("docker build error: %s", msg.Error)
		}
		if msg.ErrorDetail.Message != "" {
			return fmt.Errorf("docker build error: %s", msg.ErrorDetail.Message)
		}
		line := strings.TrimSpace(msg.Stream)
		if line != "" && progressCb != nil {
			if strings.HasPrefix(line, "Step ") && pct < 90 {
				pct += 15
				if pct > 90 {
					pct = 90
				}
			} else if strings.HasPrefix(line, "Successfully tagged") {
				pct = 100
			}
			progressCb(pct, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading build output: %w", err)
	}
	if progressCb != nil {
		progressCb(100, "Build complete")
	}
	return nil
}

// ExecInContainer runs a command inside a running managed container and returns demuxed stdout, stderr, and error.
func (d *DockerEngine) ExecInContainer(ctx context.Context, name string, cmd []string) (string, string, error) {
	cName := containerName(name)
	payload, err := json.Marshal(map[string]any{
		"AttachStdout": true,
		"AttachStderr": true,
		"Tty":          false,
		"Cmd":          cmd,
	})
	if err != nil {
		return "", "", err
	}

	createURL := fmt.Sprintf("http://docker/containers/%s/exec", url.PathEscape(cName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, createURL, bytes.NewReader(payload))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", "", fmt.Errorf("docker exec create failed status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var createRes struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&createRes); err != nil || createRes.ID == "" {
		return "", "", fmt.Errorf("invalid docker exec create response")
	}

	startPayload, _ := json.Marshal(map[string]bool{"Detach": false, "Tty": false})
	startURL := fmt.Sprintf("http://docker/exec/%s/start", url.PathEscape(createRes.ID))
	startReq, err := http.NewRequestWithContext(ctx, http.MethodPost, startURL, bytes.NewReader(startPayload))
	if err != nil {
		return "", "", err
	}
	startReq.Header.Set("Content-Type", "application/json")

	// Allow long-running disc rips/remuxes to stream until ctx cancels.
	execClient := &http.Client{
		Transport: d.client.Transport,
	}
	startResp, err := execClient.Do(startReq)
	if err != nil {
		return "", "", err
	}
	defer startResp.Body.Close()
	if startResp.StatusCode < 200 || startResp.StatusCode >= 300 {
		body, _ := io.ReadAll(startResp.Body)
		return "", "", fmt.Errorf("docker exec start failed status %d: %s", startResp.StatusCode, strings.TrimSpace(string(body)))
	}

	stdoutBuf, stderrBuf := demuxDockerStream(startResp.Body)

	inspectURL := fmt.Sprintf("http://docker/exec/%s/json", url.PathEscape(createRes.ID))
	inspectReq, err := http.NewRequestWithContext(ctx, http.MethodGet, inspectURL, nil)
	if err != nil {
		return stdoutBuf, stderrBuf, err
	}
	inspectResp, err := d.client.Do(inspectReq)
	if err != nil {
		return stdoutBuf, stderrBuf, err
	}
	defer inspectResp.Body.Close()

	var inspectRes struct {
		ExitCode int `json:"ExitCode"`
	}
	if err := json.NewDecoder(inspectResp.Body).Decode(&inspectRes); err != nil {
		return stdoutBuf, stderrBuf, fmt.Errorf("failed to decode docker exec inspect response: %w", err)
	}
	if inspectRes.ExitCode != 0 {
		return stdoutBuf, stderrBuf, fmt.Errorf("command exited with code %d", inspectRes.ExitCode)
	}
	return stdoutBuf, stderrBuf, nil
}

// demuxDockerStream parses Docker's 8-byte multiplexed stdout/stderr frame format (capped to avoid unbounded memory growth).
func demuxDockerStream(r io.Reader) (string, string) {
	const maxCapture = 256 * 1024
	var outBuf, errBuf bytes.Buffer
	header := make([]byte, 8)
	for {
		_, err := io.ReadFull(r, header)
		if err != nil {
			break
		}
		streamType := header[0]
		frameLen := binary.BigEndian.Uint32(header[4:8])
		if frameLen == 0 {
			continue
		}
		frame := make([]byte, frameLen)
		if _, err := io.ReadFull(r, frame); err != nil {
			break
		}
		if streamType == 2 {
			if errBuf.Len() < maxCapture {
				rem := maxCapture - errBuf.Len()
				if len(frame) > rem {
					frame = frame[:rem]
				}
				errBuf.Write(frame)
			}
		} else {
			if outBuf.Len() < maxCapture {
				rem := maxCapture - outBuf.Len()
				if len(frame) > rem {
					frame = frame[:rem]
				}
				outBuf.Write(frame)
			}
		}
	}
	return outBuf.String(), errBuf.String()
}

// PullImage pulls the OCI image from upstream registry and parses JSON progress stream.
func (d *DockerEngine) PullImage(ctx context.Context, image string, progressCb func(percent float64, status string)) error {
	pullURL := fmt.Sprintf("http://docker/images/create?fromImage=%s", url.QueryEscape(image))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, pullURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create pull request: %w", err)
	}

	// Large multi-GB images (e.g. open-webui ~1.6 GB compressed) can easily exceed
	// d.client.Timeout (300s). Use Timeout: 0 so active pulls are bounded by ctx instead.
	pullClient := &http.Client{
		Transport: d.client.Transport,
		Timeout:   0,
	}
	resp, err := pullClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to connect to docker daemon: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("docker pull failed with status %d: %s", resp.StatusCode, string(body))
	}

	type progressEntry struct {
		current int64
		total   int64
	}
	layers := make(map[string]progressEntry)
	var maxPercent float64

	// Stream progress lines (Docker emits JSON objects per newline)
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		var msg struct {
			ID             string `json:"id"`
			Status         string `json:"status"`
			ProgressDetail struct {
				Current int64 `json:"current"`
				Total   int64 `json:"total"`
			} `json:"progressDetail"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(line, &msg); err == nil {
			if msg.Error != "" {
				return fmt.Errorf("docker pull error: %s", msg.Error)
			}
			if msg.ID != "" && msg.ProgressDetail.Total > 0 {
				layers[msg.ID] = progressEntry{
					current: msg.ProgressDetail.Current,
					total:   msg.ProgressDetail.Total,
				}
				var sumCurrent, sumTotal int64
				for _, l := range layers {
					sumCurrent += l.current
					sumTotal += l.total
				}
				if sumTotal > 0 {
					pct := (float64(sumCurrent) / float64(sumTotal)) * 100.0
					if pct > maxPercent {
						maxPercent = pct
					}
				}
			} else if strings.HasPrefix(msg.Status, "Status: Downloaded") || strings.HasPrefix(msg.Status, "Status: Image is up to date") {
				maxPercent = 100.0
			}

			if progressCb != nil && (msg.Status != "" || maxPercent > 0) {
				progressCb(maxPercent, msg.Status)
			}
		}
	}

	return scanner.Err()
}

// IsImagePresent checks if the image exists in local Docker image cache.
func (d *DockerEngine) IsImagePresent(ctx context.Context, image string) (bool, error) {
	reqURL := fmt.Sprintf("http://docker/images/%s/json", url.PathEscape(image))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return false, err
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("unexpected status checking image: %d", resp.StatusCode)
}

// StartContainer creates and starts a container matching ContainerSpec.
func (d *DockerEngine) StartContainer(ctx context.Context, spec ContainerSpec) error {
	cName := containerName(spec.Name)

	// First inspect if container exists; recreate it if the target image, required routing env, or attached devices changed.
	existing, existingConfigImage, err := d.inspectContainerDetail(ctx, cName)
	if err == nil && existing != nil {
		imageMatches := spec.Image == "" || existingConfigImage == "" || existingConfigImage == spec.Image
		envMatches := !requiredEnvMismatch(existing.Spec.Env, spec.Env)
		devicesMatch := !requiredDevicesMissing(existing.Spec.Devices, spec.Devices)
		if imageMatches && envMatches && devicesMatch {
			if existing.Running {
				return nil
			}
			// Start existing container with matching image
			startURL := fmt.Sprintf("http://docker/containers/%s/start", url.PathEscape(cName))
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, startURL, nil)
			if err != nil {
				return err
			}
			resp, err := d.client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				d.attachSecondaryNetworks(ctx, cName, spec.Networks)
				return nil
			}
			body, _ := io.ReadAll(resp.Body)
			return fmt.Errorf("container start failed status %d: %s", resp.StatusCode, string(body))
		}
		// Image changed (upgrade/rollback): remove stale container before recreating.
		if err := d.removeContainer(ctx, cName); err != nil {
			return fmt.Errorf("failed to remove stale container %s before recreate: %w", cName, err)
		}
	}

	// Create container with resource limits and volume binds
	type portBinding struct {
		HostIP   string `json:"HostIp"`
		HostPort string `json:"HostPort"`
	}

	portBindings := make(map[string][]portBinding)
	exposedPorts := make(map[string]struct{})
	for hostPort, containerPort := range spec.Ports {
		key := fmt.Sprintf("%d/tcp", containerPort)
		portBindings[key] = []portBinding{{
			HostIP:   "127.0.0.1",
			HostPort: fmt.Sprintf("%d", hostPort),
		}}
		exposedPorts[key] = struct{}{}
	}
	for hostPort, containerPort := range spec.UDPPorts {
		key := fmt.Sprintf("%d/udp", containerPort)
		portBindings[key] = []portBinding{{
			HostIP:   "0.0.0.0",
			HostPort: fmt.Sprintf("%d", hostPort),
		}}
		exposedPorts[key] = struct{}{}
	}

	primaryNet := "sovereign-control"
	if len(spec.Networks) > 0 {
		primaryNet = spec.Networks[0]
	}

	binds := make([]string, len(spec.Volumes))
	for i, vol := range spec.Volumes {
		binds[i] = applyMediaBindPropagation(vol)
	}

	hostConfig := map[string]any{
		"Memory":            spec.MemoryLimitBytes,
		"MemoryReservation": spec.MemoryReservationBytes,
		"Binds":             binds,
		"PortBindings":      portBindings,
		"RestartPolicy":     map[string]string{"Name": "unless-stopped"},
		"NetworkMode":       primaryNet,
		"SecurityOpt":       []string{"no-new-privileges:true"},
	}

	if len(spec.Devices) > 0 {
		var dockerDevices []map[string]string
		for _, dev := range spec.Devices {
			parts := strings.Split(dev, ":")
			hostPath := parts[0]
			containerPath := hostPath
			perms := "rwm"
			if len(parts) >= 2 {
				containerPath = parts[1]
			}
			if len(parts) >= 3 {
				perms = parts[2]
			}
			dockerDevices = append(dockerDevices, map[string]string{
				"PathOnHost":        hostPath,
				"PathInContainer":   containerPath,
				"CgroupPermissions": perms,
			})
		}
		hostConfig["Devices"] = dockerDevices
	}

	createPayload := map[string]any{
		"Image":        spec.Image,
		"ExposedPorts": exposedPorts,
		"HostConfig":   hostConfig,
	}
	if len(spec.Command) > 0 {
		createPayload["Cmd"] = spec.Command
	}

	if len(spec.Env) > 0 {
		var envList []string
		keys := make([]string, 0, len(spec.Env))
		for k := range spec.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			envList = append(envList, fmt.Sprintf("%s=%s", k, spec.Env[k]))
		}
		createPayload["Env"] = envList
	}

	payloadBytes, err := json.Marshal(createPayload)
	if err != nil {
		return err
	}

	createURL := fmt.Sprintf("http://docker/containers/create?name=%s", url.QueryEscape(cName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, createURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("container create failed status %d: %s", resp.StatusCode, string(body))
	}

	// Start created container
	startURL := fmt.Sprintf("http://docker/containers/%s/start", url.PathEscape(cName))
	startReq, err := http.NewRequestWithContext(ctx, http.MethodPost, startURL, nil)
	if err != nil {
		return err
	}
	startResp, err := d.client.Do(startReq)
	if err != nil {
		return err
	}
	defer startResp.Body.Close()

	if startResp.StatusCode < 200 || startResp.StatusCode >= 300 {
		body, _ := io.ReadAll(startResp.Body)
		return fmt.Errorf("container start failed status %d: %s", startResp.StatusCode, string(body))
	}

	d.attachSecondaryNetworks(ctx, cName, spec.Networks)
	return nil
}

func (d *DockerEngine) attachSecondaryNetworks(ctx context.Context, cName string, networks []string) {
	if len(networks) <= 1 {
		return
	}
	primaryNet := networks[0]
	for _, netName := range networks[1:] {
		if netName == primaryNet {
			continue
		}
		connectURL := fmt.Sprintf("http://docker/networks/%s/connect", url.PathEscape(netName))
		bodyData, _ := json.Marshal(map[string]string{"Container": cName})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, connectURL, bytes.NewReader(bodyData))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := d.client.Do(req)
		if err != nil {
			d.logger.Warn("failed to attach container to secondary network", "container", cName, "network", netName, "error", err)
			continue
		}
		_ = resp.Body.Close()
	}
}

// StopContainer stops running container instance.
func (d *DockerEngine) StopContainer(ctx context.Context, name string) error {
	cName := containerName(name)
	stopURL := fmt.Sprintf("http://docker/containers/%s/stop", url.PathEscape(cName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, stopURL, nil)
	if err != nil {
		return err
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("stop container %s failed status %d: %s", name, resp.StatusCode, string(body))
}

// RestartContainer restarts container instance.
func (d *DockerEngine) RestartContainer(ctx context.Context, name string) error {
	cName := containerName(name)
	restartURL := fmt.Sprintf("http://docker/containers/%s/restart", url.PathEscape(cName))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, restartURL, nil)
	if err != nil {
		return err
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("restart container %s failed status %d: %s", name, resp.StatusCode, string(body))
	}
	return nil
}

func (d *DockerEngine) removeContainer(ctx context.Context, cName string) error {
	delURL := fmt.Sprintf("http://docker/containers/%s?force=true", url.PathEscape(cName))
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, delURL, nil)
	if err != nil {
		return err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	body, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("remove container %s failed status %d: %s", cName, resp.StatusCode, string(body))
}

// InspectContainer gets container details.
func (d *DockerEngine) InspectContainer(ctx context.Context, name string) (*ContainerInfo, error) {
	info, _, err := d.inspectContainerDetail(ctx, name)
	return info, err
}

func (d *DockerEngine) inspectContainerDetail(ctx context.Context, name string) (*ContainerInfo, string, error) {
	cName := containerName(name)
	reqURL := fmt.Sprintf("http://docker/containers/%s/json", url.PathEscape(cName))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, "", err
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, "", errors.New("container not found")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, "", fmt.Errorf("inspect container %s failed status %d: %s", name, resp.StatusCode, string(body))
	}

	var data struct {
		ID     string `json:"Id"`
		Name   string `json:"Name"`
		Image  string `json:"Image"`
		Config struct {
			Image string   `json:"Image"`
			Env   []string `json:"Env"`
		} `json:"Config"`
		HostConfig struct {
			Devices []struct {
				PathOnHost        string `json:"PathOnHost"`
				PathInContainer   string `json:"PathInContainer"`
				CgroupPermissions string `json:"CgroupPermissions"`
			} `json:"Devices"`
		} `json:"HostConfig"`
		State struct {
			Running bool   `json:"Running"`
			Status  string `json:"Status"`
			Health  *struct {
				Status string `json:"Status"`
			} `json:"Health"`
		} `json:"State"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, "", err
	}

	envMap := make(map[string]string, len(data.Config.Env))
	for _, entry := range data.Config.Env {
		if k, v, ok := strings.Cut(entry, "="); ok {
			envMap[k] = v
		}
	}

	devices := make([]string, 0, len(data.HostConfig.Devices))
	for _, dev := range data.HostConfig.Devices {
		if dev.PathOnHost != "" {
			devices = append(devices, dev.PathOnHost+":"+dev.PathInContainer+":"+dev.CgroupPermissions)
		}
	}

	healthStatus := ""
	if data.State.Health != nil {
		healthStatus = strings.ToLower(strings.TrimSpace(data.State.Health.Status))
	}

	return &ContainerInfo{
		ID:           data.ID,
		Name:         strings.TrimPrefix(data.Name, "/"),
		Image:        data.Image,
		Running:      data.State.Running,
		Status:       data.State.Status,
		HealthStatus: healthStatus,
		Spec:         ContainerSpec{Env: envMap, Devices: devices},
	}, data.Config.Image, nil
}

// requiredDevicesMissing returns true when any desired host device path is not yet mapped on the container.
func requiredDevicesMissing(existing, desired []string) bool {
	if len(desired) == 0 {
		return false
	}
	present := make(map[string]bool, len(existing))
	for _, d := range existing {
		hostPath := strings.SplitN(d, ":", 2)[0]
		present[hostPath] = true
	}
	for _, d := range desired {
		hostPath := strings.SplitN(d, ":", 2)[0]
		if !present[hostPath] {
			return true
		}
	}
	return false
}

// requiredEnvKeys lists routing environment keys that force a container recreate if drifted on upgrade.
var requiredEnvKeys = []string{
	"ND_BASEURL",
	"PAPERLESS_SECRET_KEY",
	"PAPERLESS_DBENGINE",
	"PAPERLESS_URL",
	"PAPERLESS_FORCE_SCRIPT_NAME",
	"GRANIAN_URL_PATH_PREFIX",
	"PAPERLESS_STATIC_URL",
	"PAPERLESS_ALLOWED_HOSTS",
	"PAPERLESS_OCR_LANGUAGE",
	"PAPERLESS_AI_ENABLED",
	"PAPERLESS_AI_LLM_BACKEND",
	"PAPERLESS_AI_LLM_ENDPOINT",
	"PAPERLESS_AI_LLM_MODEL",
	"PAPERLESS_AI_LLM_OUTPUT_LANGUAGE",
	"BYPASS_EMBEDDING_AND_RETRIEVAL",
	"HF_HUB_OFFLINE",
	"LLAMA_ARG_FLASH_ATTN",
	"LLAMA_ARG_CTX_SIZE",
}

func requiredEnvMismatch(existing, desired map[string]string) bool {
	for _, key := range requiredEnvKeys {
		want, ok := desired[key]
		if !ok {
			continue
		}
		if existing == nil || existing[key] != want {
			return true
		}
	}
	return false
}

// ProbeHealth checks if the container is healthy by inspecting running state
// and Docker's HEALTHCHECK status when defined.
func (d *DockerEngine) ProbeHealth(ctx context.Context, name string) (bool, error) {
	info, err := d.InspectContainer(ctx, name)
	if err != nil {
		return false, err
	}
	if !info.Running {
		return false, nil
	}
	switch strings.ToLower(strings.TrimSpace(info.HealthStatus)) {
	case "starting", "unhealthy":
		return false, nil
	default:
		return true, nil
	}
}

// ContainerMemoryUsage queries Docker Engine /containers/{name}/stats?stream=false
// and returns live working-set memory usage matching `docker stats` (cgroup v2
// usage - inactive_file; cgroup v1 fallback usage - cache).
func (d *DockerEngine) ContainerMemoryUsage(ctx context.Context, name string) (int64, error) {
	cName := containerName(name)
	statsCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	statsURL := fmt.Sprintf("http://docker/containers/%s/stats?stream=false", url.PathEscape(cName))
	req, err := http.NewRequestWithContext(statsCtx, http.MethodGet, statsURL, nil)
	if err != nil {
		return 0, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return 0, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("container stats failed with status %d", resp.StatusCode)
	}

	var payload struct {
		MemoryStats struct {
			Usage uint64 `json:"usage"`
			Stats struct {
				InactiveFile uint64 `json:"inactive_file"`
				Cache        uint64 `json:"cache"`
			} `json:"stats"`
		} `json:"memory_stats"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&payload); err != nil {
		return 0, err
	}
	return ComputeContainerMemoryBytes(
		payload.MemoryStats.Usage,
		payload.MemoryStats.Stats.InactiveFile,
		payload.MemoryStats.Stats.Cache,
	), nil
}

// ComputeContainerMemoryBytes calculates container working-set memory usage matching Docker CLI.
func ComputeContainerMemoryBytes(usage, inactiveFile, cache uint64) int64 {
	var used uint64
	switch {
	case inactiveFile > 0 && usage > inactiveFile:
		used = usage - inactiveFile
	case cache > 0 && usage > cache:
		used = usage - cache
	default:
		used = usage
	}
	if used > uint64(1<<62) {
		return 0
	}
	return int64(used)
}

// ComposeServiceSpec represents a service entry in Docker Compose YAML.
type ComposeServiceSpec struct {
	Image         string            `yaml:"image"`
	ContainerName string            `yaml:"container_name"`
	Restart       string            `yaml:"restart"`
	Ports         []string          `yaml:"ports,omitempty"`
	Volumes       []string          `yaml:"volumes,omitempty"`
	Devices       []string          `yaml:"devices,omitempty"`
	Environment   map[string]string `yaml:"environment,omitempty"`
	Command       []string          `yaml:"command,omitempty"`
	Deploy        *ComposeDeploy    `yaml:"deploy,omitempty"`
	Networks      []string          `yaml:"networks,omitempty"`
}

type ComposeDeploy struct {
	Resources ComposeResources `yaml:"resources"`
}

type ComposeResources struct {
	Limits       ComposeResourceLimits `yaml:"limits"`
	Reservations ComposeResourceLimits `yaml:"reservations"`
}

type ComposeResourceLimits struct {
	Memory string `yaml:"memory"`
}

type ComposeFile struct {
	Services map[string]ComposeServiceSpec `yaml:"services"`
	Networks map[string]map[string]any     `yaml:"networks"`
}

// SynthesizeComposeSpec generates and atomically persists a Compose v2 spec for a service.
func SynthesizeComposeSpec(dataDir string, spec ContainerSpec) (string, error) {
	composeDir := filepath.Join(dataDir, "state", "compose")
	if err := os.MkdirAll(composeDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create compose directory: %w", err)
	}

	ports := make([]string, 0, len(spec.Ports)+len(spec.UDPPorts))
	tcpKeys := make([]int, 0, len(spec.Ports))
	for k := range spec.Ports {
		tcpKeys = append(tcpKeys, k)
	}
	sort.Ints(tcpKeys)
	for _, hostPort := range tcpKeys {
		ports = append(ports, fmt.Sprintf("127.0.0.1:%d:%d", hostPort, spec.Ports[hostPort]))
	}

	udpKeys := make([]int, 0, len(spec.UDPPorts))
	for k := range spec.UDPPorts {
		udpKeys = append(udpKeys, k)
	}
	sort.Ints(udpKeys)
	for _, hostPort := range udpKeys {
		ports = append(ports, fmt.Sprintf("%d:%d/udp", hostPort, spec.UDPPorts[hostPort]))
	}

	// Format memory bounds in megabytes for Compose compatibility
	limitMB := spec.MemoryLimitBytes / (1024 * 1024)
	resMB := spec.MemoryReservationBytes / (1024 * 1024)

	networks := spec.Networks
	if len(networks) == 0 {
		networks = []string{"sovereign-ingress", "sovereign-control"}
	}
	networksMap := make(map[string]map[string]any)
	for _, n := range networks {
		networksMap[n] = map[string]any{"external": true}
	}

	composeData := ComposeFile{
		Services: map[string]ComposeServiceSpec{
			spec.Name: {
				Image:         spec.Image,
				ContainerName: "sovereign-" + spec.Name,
				Restart:       "unless-stopped",
				Ports:         ports,
				Volumes:       spec.Volumes,
				Devices:       spec.Devices,
				Environment:   spec.Env,
				Command:       spec.Command,
				Deploy: &ComposeDeploy{
					Resources: ComposeResources{
						Limits: ComposeResourceLimits{
							Memory: fmt.Sprintf("%dM", limitMB),
						},
						Reservations: ComposeResourceLimits{
							Memory: fmt.Sprintf("%dM", resMB),
						},
					},
				},
				Networks: networks,
			},
		},
		Networks: networksMap,
	}

	yamlBytes, err := yaml.Marshal(composeData)
	if err != nil {
		return "", fmt.Errorf("failed to marshal compose yaml: %w", err)
	}

	destPath := filepath.Join(composeDir, spec.Name+".yaml")
	if err := fsutil.AtomicWriteFile(destPath, yamlBytes, 0644); err != nil {
		return "", fmt.Errorf("failed to persist compose file: %w", err)
	}

	return destPath, nil
}

// applyMediaBindPropagation adds rslave propagation to media bind mounts so NAS shares
// mounted by sovereign-daemon (with :rshared) become visible inside spoke containers.
func applyMediaBindPropagation(vol string) string {
	parts := strings.Split(vol, ":")
	if len(parts) < 2 {
		return vol
	}
	src := parts[0]
	if !strings.Contains(src, "/media") {
		return vol
	}
	if len(parts) == 2 {
		return vol + ":rslave"
	}
	opts := parts[2]
	for _, opt := range strings.Split(opts, ",") {
		switch strings.TrimSpace(opt) {
		case "shared", "rshared", "slave", "rslave", "private", "rprivate":
			return vol
		}
	}
	parts[2] = opts + ",rslave"
	return strings.Join(parts, ":")
}
