// uagent docker-controller: the only service allowed to talk to Docker.
//
// It exposes a deliberately tiny API: create a disposable copy of the
// backend container, and destroy one by id. Callers may choose another image of the same app (a backend built with another desktop),
// a command, mounts or any other Docker parameter. The only per-container
// input is the content of the config.json the copy starts with. It speaks
// the Docker Engine API over the local unix socket, so no Docker CLI is needed.
//
// The shared secret with the backend needs no setup: when CONTROLLER_TOKEN is
// not set, a token is generated once and stored in CONTROLLER_TOKEN_FILE,
// which both services mount (a small named volume in docker-compose.yml).
package main

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	labelManaged     = "uagent.disposable"
	labelOwner       = "uagent.owner"
	labelComposeSvc  = "com.docker.compose.service"
	namePrefix       = "uagent-disp-"
	pidsLimit        = 1024
	socketPath       = "/var/run/docker.sock"
	tokenFileDefault = "/run/uagent-controller/token"
	// maxConfigBytes bounds the config.json a caller may seed into a copy.
	maxConfigBytes = 1 << 20
	configFileName = "config.json"
	dataMountPoint = "/data"
)

var (
	errBadRequest = errors.New("bad request")
	errNotFound   = errors.New("not found")

	errUnauth     = errors.New("unauthorized")
	containerIDRe = regexp.MustCompile(`^[a-f0-9]{12,64}$`)
	token         = os.Getenv("CONTROLLER_TOKEN")
	tokenFile     = envOr("CONTROLLER_TOKEN_FILE", tokenFileDefault)
	sourceService = envOr("SOURCE_SERVICE", "backend")
	// kdeImageTag is the backend built with KDE Plasma, built on demand.
	kdeImageTag = envOr("KDE_IMAGE_TAG", "useless-agent-backend-kde:latest")
	// kdeDesktopTag is the Plasma desktop over the app image: minutes to
	// build, only when missing. The KDE image is the app's current server
	// binary on top of it: seconds, whenever the app image changes.
	kdeDesktopTag = envOr("KDE_DESKTOP_IMAGE_TAG", "useless-agent-backend-kde:desktop")
	baseLabel     = "uagent.base"
	listenAddr    = envOr("LISTEN_ADDR", ":8090")
)

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// ---------- Docker Engine API (subsets) ----------

type containerConfig struct {
	Env        []string          `json:"Env"`
	Labels     map[string]string `json:"Labels"`
	Cmd        []string          `json:"Cmd"`
	Entrypoint []string          `json:"Entrypoint"`
	WorkingDir string            `json:"WorkingDir"`
	User       string            `json:"User"`
	Image      string            `json:"Image"`
}

type containerInspect struct {
	ID     string          `json:"Id"`
	Name   string          `json:"Name"`
	Image  string          `json:"Image"`
	Config containerConfig `json:"Config"`
	// The resolvers the template was started with (compose `dns:`), so that
	// a disposable copy resolves through the same servers. Without them Docker
	// would hand the copy the host's own resolver chain.
	HostConfig struct {
		Dns        []string `json:"Dns"`
		DnsSearch  []string `json:"DnsSearch"`
		DnsOptions []string `json:"DnsOptions"`
	} `json:"HostConfig"`
	State struct {
		Running bool `json:"Running"`
	} `json:"State"`
	NetworkSettings struct {
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

type networkInspect struct {
	ID         string `json:"Id"`
	Name       string `json:"Name"`
	Containers map[string]struct {
		Name        string `json:"Name"`
		IPv4Address string `json:"IPv4Address"`
	} `json:"Containers"`
}

// ---------- docker client ----------

type dockerClient struct {
	http *http.Client
}

func newDockerClient() *dockerClient {
	tr := &http.Transport{}
	tr.Dial = func(_, _ string) (net.Conn, error) { return net.Dial("unix", socketPath) }
	return &dockerClient{http: &http.Client{Transport: tr, Timeout: 60 * time.Second}}
}

func (c *dockerClient) do(method, path string, body, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://docker"+path, rdr)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.doReq(req, out)
}

// doReq performs a request against the Docker API and decodes a JSON answer.
func (c *dockerClient) doReq(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("docker: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("docker %s %s: %s", req.Method, req.URL.Path, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *dockerClient) inspectContainer(id string) (*containerInspect, error) {
	var ci containerInspect
	if err := c.do("GET", "/containers/"+id+"/json", nil, &ci); err != nil {
		return nil, err
	}
	return &ci, nil
}

// imageExists reports whether the daemon still knows an image reference.
func (c *dockerClient) imageExists(ref string) bool {
	if strings.TrimSpace(ref) == "" {
		return false
	}
	return c.do("GET", "/images/"+ref+"/json", nil, nil) == nil
}

// ownNetwork finds the network this sidecar is attached to, which is the
// compose network the disposable containers must join as well.
func (c *dockerClient) ownNetwork() (*networkInspect, error) {
	self := map[string]bool{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok {
			self[ipn.IP.String()] = true
		}
	}
	var list []struct {
		ID string `json:"Id"`
	}
	if err := c.do("GET", "/networks", nil, &list); err != nil {
		return nil, err
	}
	for _, n := range list {
		var full networkInspect
		// A network may vanish between list and inspect; skip such races.
		if err := c.do("GET", "/networks/"+n.ID, nil, &full); err != nil {
			continue
		}
		for _, ep := range full.Containers {
			if self[strings.SplitN(ep.IPv4Address, "/", 2)[0]] {
				return &full, nil
			}
		}
	}
	return nil, errors.New("cannot determine the docker network of the controller")
}

// source returns the running compose service container that serves as the
// template, plus the network it lives on.
func (c *dockerClient) source(net *networkInspect) (*containerInspect, error) {
	for id := range net.Containers {
		ci, err := c.inspectContainer(id)
		if err != nil {
			continue
		}
		if ci.Config.Labels[labelComposeSvc] == sourceService &&
			ci.Config.Labels[labelManaged] != "true" && ci.State.Running {
			return ci, nil
		}
	}
	return nil, fmt.Errorf("no running compose service %q on the compose network", sourceService)
}

func (c *dockerClient) managedCount() (int, error) {
	var list []json.RawMessage
	filters := `{"label":["` + labelManaged + `=true"]}`
	path := "/containers/json?all=1&filters=" + url.QueryEscape(filters)
	if err := c.do("GET", path, nil, &list); err != nil {
		return 0, err
	}
	return len(list), nil
}

// purgeManaged removes every disposable container and its private data volume
// left over from a previous session. Disposables are per-session by design, so
// a compose restart must not resurrect them.
func (c *dockerClient) purgeManaged() (int, error) {
	var list []struct {
		ID    string   `json:"Id"`
		Names []string `json:"Names"`
	}
	filters := `{"label":["` + labelManaged + `=true"]}`
	path := "/containers/json?all=1&filters=" + url.QueryEscape(filters)
	if err := c.do("GET", path, nil, &list); err != nil {
		return 0, err
	}
	n := 0
	for _, item := range list {
		if err := c.remove(item.ID); err != nil {
			log.Printf("purge: remove %s: %v", item.ID, err)
			continue
		}
		if len(item.Names) > 0 {
			_ = c.removeVolume(strings.TrimPrefix(item.Names[0], "/"))
		}
		n++
	}
	return n, nil
}

func (c *dockerClient) remove(id string) error {
	return c.do("DELETE", "/containers/"+id+"?force=1&v=1", nil, nil)
}

func (c *dockerClient) removeVolume(name string) error {
	return c.do("DELETE", "/volumes/"+name, nil, nil)
}

// kdeDockerfile derives the KDE Plasma build of the app from the template's
// own image: the same app, the other desktop, and a session start that
// honours DESKTOP=kde. The context is empty — everything is in the file.
const kdeDockerfile = `FROM %s
USER root
# falkon (installed below) links its spell-check dictionaries into
# /usr/share/qt5/, which does not exist when only Qt6 is installed (falkon is
# Qt6 now): ln fails and dpkg aborts the whole install. The directory is
# created first.
# Three layers on purpose: a build that is interrupted (a compose restart)
# keeps its finished layers; the next one resumes after them.
RUN mkdir -p /usr/share/qt5 && \
    apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends kde-plasma-desktop \
    && apt-get autoremove -y && rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      konsole dolphin kate falkon \
    && apt-get autoremove -y && rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*
# kde-plasma-desktop depends on "plasma-session-wayland | plasma-session-x11"
# and apt takes the Wayland one; under Xvfb the X11 session is the one that
# runs, with its window manager — which it only recommends, so with
# --no-install-recommends neither comes along (no kwin: no panel, no window
# management).
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      plasma-session-x11 kwin-x11 \
    && apt-get autoremove -y && rm -rf /var/lib/apt/lists/* /var/cache/apt/archives/*
ENV DESKTOP=kde DISPLAY=:2
RUN printf '%%s\n' \
  '#!/bin/bash' \
  'mkdir -p "${DATA_DIR:-/data}/logs" "${ARTIFACTS_DIR:-/data/artifacts}"' \
  'rm -f /tmp/.X2-lock /tmp/.X11-unix/X2' \
  'Xvfb :2 -screen 0 1920x1080x24 & XVFB_PID=$!' \
  'sleep 3' \
  'if [ "${DESKTOP:-xfce}" = "kde" ]; then DISPLAY=:2 startplasma-x11 & else DISPLAY=:2 startxfce4 & fi' \
  'DESKTOP_PID=$!' \
  'sleep 8' \
  'cleanup() { kill $XVFB_PID 2>/dev/null; kill $DESKTOP_PID 2>/dev/null; exit 0; }' \
  'trap cleanup SIGTERM SIGINT' \
  'exec ./main -ip=${BIND_IP:-} -port=${PORT:-8080} -display=${DISPLAY:-:2} -data-dir=${DATA_DIR:-/data} -config=${CONFIG_PATH:-/data/config.json} -provider=${PROVIDER:-} -key=${API_KEY:-} -model=${MODEL:-} -base-url=${BASE_URL:-}' \
  > /app/start.sh && chmod +x /app/start.sh
`

// kdeAppDockerfile puts the app image's current server binary on top of the
// KDE desktop image (first %s: the app image, named as a stage; second: the
// desktop image).
const kdeAppDockerfile = `FROM %s AS app
FROM %s
COPY --from=app /app/main /app/main
`

var buildMu sync.Mutex

// buildImage builds an image that does not exist yet, from a base image,
// with the given Dockerfile (its one %s is the base). Builds are
// serialized; a concurrent request for an image being built waits for it.
func (c *dockerClient) buildImage(tag, base, dockerfile string) error {
	buildMu.Lock()
	defer buildMu.Unlock()
	if c.imageExists(tag) {
		return nil // built meanwhile
	}
	return c.buildLocked(tag, fmt.Sprintf(dockerfile, base), nil)
}

// ensureKdeImage makes the KDE image current: the desktop image exists
// (built from the app image when missing — minutes), and the KDE image
// carries the app image's current binary, which its label records (seconds).
var errDesktopBuilding = errors.New("the KDE desktop image is being built (the first time takes about 15 minutes); try again in a few minutes")

var desktopBuildStarted atomic.Bool

// ensureKdeImage makes the KDE image current: the desktop image exists (its
// first build takes minutes and runs in the background — a request never
// waits for it), and the KDE image carries the app image's current binary
// (seconds, in the request).
func (c *dockerClient) ensureKdeImage(base string) error {
	if !c.imageExists(kdeDesktopTag) {
		if desktopBuildStarted.CompareAndSwap(false, true) {
			go func() {
				defer desktopBuildStarted.Store(false)
				buildMu.Lock()
				defer buildMu.Unlock()
				if !c.imageExists(kdeDesktopTag) {
					if err := c.buildLocked(kdeDesktopTag, fmt.Sprintf(kdeDockerfile, base), nil); err != nil {
						log.Printf("building %s in the background failed (it will be tried again on request): %v", kdeDesktopTag, err)
					}
				}
			}()
		}
		return errDesktopBuilding
	}
	buildMu.Lock()
	defer buildMu.Unlock()
	if !c.imageExists(kdeDesktopTag) {
		return errDesktopBuilding
	}
	baseID, _ := c.imageMeta(base)
	if _, labels := c.imageMeta(kdeImageTag); baseID != "" && labels[baseLabel] == baseID {
		return nil
	}
	return c.buildLocked(kdeImageTag, fmt.Sprintf(kdeAppDockerfile, base, kdeDesktopTag), url.Values{"labels": {`{"` + baseLabel + `":"` + baseID + `"}`}})
}

// imageMeta is an image's id and labels ("" when it does not exist).
func (c *dockerClient) imageMeta(ref string) (string, map[string]string) {
	var m struct {
		ID     string `json:"Id"`
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
	}
	if c.do("GET", "/images/"+ref+"/json", nil, &m) != nil {
		return "", nil
	}
	return m.ID, m.Config.Labels
}

// buildLocked builds one image from a ready Dockerfile; the caller holds
// buildMu. Query parameters extra (e.g. labels) join the build request.
func (c *dockerClient) buildLocked(tag, dockerfile string, extra url.Values) error {
	ctx, err := buildContext(dockerfile)
	if err != nil {
		return err
	}
	buildURL := "http://docker/build?t=" + url.QueryEscape(tag) + "&dockerfile=Dockerfile&rm=1"
	if len(extra) > 0 {
		buildURL += "&" + extra.Encode()
	}
	req, err := http.NewRequest(http.MethodPost, buildURL, bytes.NewReader(ctx))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-tar")
	client := &http.Client{Transport: c.http.Transport, Timeout: 30 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("build %s: %w", tag, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("build %s: %s", tag, strings.TrimSpace(string(body)))
	}
	// The build stream reports its own outcome line by line.
	for _, line := range strings.Split(string(body), "\n") {
		var ev struct {
			Error     string `json:"error"`
			Stream    string `json:"stream"`
			AuxDetail string `json:"auxDetail"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		if ev.Error != "" {
			return fmt.Errorf("build %s: %s", tag, ev.Error)
		}
	}
	if !c.imageExists(tag) {
		return fmt.Errorf("build %s: the image did not appear", tag)
	}
	log.Printf("built image %s", tag)
	return nil
}

// buildContext is a tar archive holding only a Dockerfile.
func buildContext(dockerfile string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	hdr := &tar.Header{Name: "Dockerfile", Mode: 0o644, Size: int64(len(dockerfile)), Format: tar.FormatPAX}
	if err := tw.WriteHeader(hdr); err != nil {
		return nil, err
	}
	if _, err := tw.Write([]byte(dockerfile)); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// validImageRef accepts a Docker image reference (optionally registry host
// and path, then repository, optionally :tag): nothing that could be read
// as a flag, a path on the host, or a shell anything.
func validImageRef(ref string) bool {
	if ref == "" || len(ref) > 256 {
		return false
	}
	for _, c := range ref {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("_.:/-@", c)) {
			return false
		}
	}
	return true
}

// chooseImage picks the image a disposable copy is created from.
//
// A running container's inspect data keeps pointing at the image ID it was
// created from. A rebuild ("docker compose up --build") replaces that image,
// and the old ID can disappear from the image store while the container keeps
// running. Creating a copy then fails with "No such image". Prefer the exact
// image the template runs on, and fall back to the reference (tag) it was
// created from, which now points at the rebuilt image.
func chooseImage(src *containerInspect, imageExists func(string) bool) (string, error) {
	for _, ref := range []string{src.Image, src.Config.Image} {
		if imageExists(ref) {
			return ref, nil
		}
	}
	return "", fmt.Errorf("image %q is not available in Docker; rebuild the %q service",
		src.Config.Image, sourceService)
}

// create starts a new container from the template's image and environment,
// attached to the compose network, with a private /data volume. seedConfig,
// when not empty, is written into that volume, at the path where the template
// itself keeps its config file, before the container starts.
func (c *dockerClient) create(src *containerInspect, net *networkInspect, name, owner, image string, seedConfig []byte) (*containerInspect, error) {
	body := map[string]any{
		"Image":      image,
		"Labels":     map[string]string{labelManaged: "true", labelOwner: owner},
		"Env":        templateEnv(src.Config.Env),
		"Cmd":        src.Config.Cmd,
		"Entrypoint": src.Config.Entrypoint,
		"WorkingDir": src.Config.WorkingDir,
		"User":       src.Config.User,
		"HostConfig": map[string]any{
			"PidsLimit": pidsLimit,
			// Never throttle CPU via cgroups; give desktop apps (KDE/Qt/X11)
			// generous /dev/shm (512 MiB instead of Docker's 64 MiB default).
			"NanoCpus":  int64(0),
			"CpuQuota":  int64(0),
			"ShmSize":   int64(512 << 20),
			"Binds":     []string{name + ":/data"},
			// Same resolvers as the template (e.g. compose dns: 1.1.1.1 ...).
			// Every desktop is created by this one function, so Xfce and KDE
			// copies resolve identically.
			"Dns":        src.HostConfig.Dns,
			"DnsSearch":  src.HostConfig.DnsSearch,
			"DnsOptions": src.HostConfig.DnsOptions,
		},
		"NetworkingConfig": map[string]any{
			"EndpointsConfig": map[string]any{net.Name: map[string]any{}},
		},
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := c.do("POST", "/containers/create?name="+name, body, &created); err != nil {
		return nil, err
	}
	if len(seedConfig) > 0 {
		relPath := seedRelativePath(src.Config.Env)
		archive, err := configTar(seedConfig, relPath)
		if err != nil {
			_ = c.remove(created.ID)
			_ = c.removeVolume(name)
			return nil, err
		}
		// Extracting into the not-yet-started container writes through the
		// volume mount, so the app finds the file on its first start.
		if err := c.putArchive(created.ID, dataMountPoint, archive); err != nil {
			_ = c.remove(created.ID)
			_ = c.removeVolume(name)
			return nil, fmt.Errorf("write %s: %w", relPath, err)
		}
	}
	startErr := c.do("POST", "/containers/"+created.ID+"/start", nil, nil)
	if startErr != nil {
		_ = c.remove(created.ID)
		_ = c.removeVolume(name)
		return nil, startErr
	}
	// The IP is assigned asynchronously right after start; wait briefly for it.
	var ci *containerInspect
	var err error
	for i := 0; i < 50; i++ {
		ci, err = c.inspectContainer(created.ID)
		if err == nil && ci.NetworkSettings.Networks[net.Name].IPAddress != "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		_ = c.remove(created.ID)
		return nil, err
	}
	if ci.NetworkSettings.Networks[net.Name].IPAddress == "" {
		_ = c.remove(created.ID)
		_ = c.removeVolume(name)
		return nil, errors.New("disposable container did not get an IP address")
	}
	return ci, nil
}

// templateEnv returns the template's environment minus the credentials for
// this controller, so a disposable container cannot create more containers.
func templateEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, e := range env {
		if strings.HasPrefix(e, "CONTROLLER_") {
			continue
		}
		out = append(out, e)
	}
	return out
}

// putArchive extracts a tar stream into a container's filesystem at path.
func (c *dockerClient) putArchive(id, path string, archive []byte) error {
	req, err := http.NewRequest(http.MethodPut, "http://docker/containers/"+id+"/archive?path="+url.QueryEscape(path), bytes.NewReader(archive))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-tar")
	return c.doReq(req, nil)
}

// seedRelativePath returns where, relative to the private /data volume, the
// template keeps its config file: its own CONFIG_PATH when that lies inside
// /data, otherwise "config.json". Only the location is derived here; the
// content is whatever the backend sends.
func seedRelativePath(env []string) string {
	for _, e := range env {
		if value, ok := strings.CutPrefix(e, "CONFIG_PATH="); ok && value != "" {
			if rel, ok := strings.CutPrefix(filepath.Clean(value), dataMountPoint+"/"); ok {
				return rel
			}
		}
	}
	return configFileName
}

// configTar wraps a config file in a tar stream for putArchive, including
// entries for any parent folders so they are created on extraction.
func configTar(configJSON []byte, relPath string) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	// Parent folders first, by their full relative path, so extraction
	// creates them in the fresh volume.
	prefix := ""
	for _, part := range strings.Split(path.Dir(relPath), "/") {
		if part == "." || part == "" {
			continue
		}
		prefix = path.Join(prefix, part)
		if err := tw.WriteHeader(&tar.Header{Name: prefix + "/", Mode: 0o755, Typeflag: tar.TypeDir}); err != nil {
			return nil, err
		}
	}
	hdr := &tar.Header{
		Name:    relPath,
		Mode:    0o644,
		Size:    int64(len(configJSON)),
		ModTime: time.Now(),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return nil, err
	}
	if _, err := tw.Write(configJSON); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// decodeSeedConfig decodes the base64 config.json a caller wants a copy to
// start with. An empty value means "no config to seed".
func decodeSeedConfig(b64 string) ([]byte, error) {
	if strings.TrimSpace(b64) == "" {
		return nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("%w: config is not valid base64", errBadRequest)
	}
	if len(raw) == 0 || len(raw) > maxConfigBytes {
		return nil, fmt.Errorf("%w: config size out of range", errBadRequest)
	}
	if !json.Valid(raw) || !strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		return nil, fmt.Errorf("%w: config is not a JSON object", errBadRequest)
	}
	return raw, nil
}

// loadOrCreateToken returns the shared token stored in path, creating it on
// first use. It returns "" when no token can be established.
func loadOrCreateToken(path string) string {
	if path == "" {
		return ""
	}
	if data, err := os.ReadFile(path); err == nil {
		if t := strings.TrimSpace(string(data)); len(t) >= 32 {
			return t
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		log.Printf("cannot generate token: %v", err)
		return ""
	}
	t := hex.EncodeToString(key)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Printf("cannot create token directory %s: %v", filepath.Dir(path), err)
		return ""
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(t+"\n"), 0o644); err != nil {
		log.Printf("cannot write token file %s: %v", path, err)
		return ""
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("cannot publish token file %s: %v", path, err)
		return ""
	}
	log.Printf("generated a new shared token in %s", path)
	return t
}

// ---------- HTTP API ----------

type apiHandler func(http.ResponseWriter, *http.Request) error

func main() {
	if token == "" {
		token = loadOrCreateToken(tokenFile)
	}
	// Without a token the service stays up but refuses everything, so the
	// rest of the stack is unaffected and the feature is simply unavailable.
	if token == "" {
		log.Print("no shared token available (set CONTROLLER_TOKEN or mount a writable volume at " + tokenFile + "): disposable containers are disabled")
	}
	d := newDockerClient()
	// Disposables never survive a restart: purge what the previous session left.
	for attempt := 1; attempt <= 5; attempt++ {
		n, err := d.purgeManaged()
		if err == nil {
			if n > 0 {
				log.Printf("purged %d disposable container(s) from a previous session", n)
			}
			break
		}
		log.Printf("purging disposable containers (attempt %d): %v", attempt, err)
		time.Sleep(2 * time.Second)
	}

	mux := http.NewServeMux()
	// The other desktop's image is built in the background at startup, so
	// that by the time somebody asks for a KDE container it is there.
	go func() {
		net, err := d.ownNetwork()
		if err != nil {
			return
		}
		src, err := d.source(net)
		if err != nil {
			return
		}
		base, err := chooseImage(src, d.imageExists)
		if err == nil {
			if err := d.ensureKdeImage(base); err != nil && !errors.Is(err, errDesktopBuilding) {
				log.Printf("building %s in the background failed (it will be tried again on request): %v", kdeImageTag, err)
			}
		}
	}()

	mux.HandleFunc("GET /health", withAuth(handleHealth(d)))
	mux.HandleFunc("POST /containers", withAuth(handleCreate(d)))
	mux.HandleFunc("GET /containers", withAuth(handleList(d)))
	mux.HandleFunc("DELETE /containers/{id}", withAuth(handleDelete(d)))

	log.Printf("docker-controller listening on %s", listenAddr)
	srv := &http.Server{Addr: listenAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func withAuth(h apiHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			writeErr(w, http.StatusServiceUnavailable, errors.New("docker-controller is not configured: CONTROLLER_TOKEN is empty"))
			return
		}
		presented := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(presented, []byte("Bearer "+token)) != 1 {
			writeErr(w, http.StatusUnauthorized, errUnauth)
			return
		}
		if err := h(w, r); err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, errBadRequest):
				status = http.StatusBadRequest
			case errors.Is(err, errNotFound):
				status = http.StatusNotFound
			case errors.Is(err, errDesktopBuilding):
				status = http.StatusServiceUnavailable
			}
			log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
			writeErr(w, status, err)
		}
	}
}

func writeErr(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func writeOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano()&0xffffffff, 16)
	}
	return hex.EncodeToString(b)
}

// handleHealth also proves that Docker is actually reachable, so callers can
// treat it as "this deployment can create disposable containers".
func handleHealth(d *dockerClient) apiHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		if _, err := d.managedCount(); err != nil {
			return fmt.Errorf("docker is not reachable: %w", err)
		}
		writeOK(w, map[string]string{"status": "ok"})
		return nil
	}
}

func handleCreate(d *dockerClient) apiHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		var req struct {
			Owner  string `json:"owner"`
			Config string `json:"config"`
			Image  string `json:"image"` // optional: another image of the same app (another desktop)
		}
		// base64 of the config plus overhead
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*maxConfigBytes)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: invalid JSON", errBadRequest)
		}
		owner := strings.TrimSpace(req.Owner)
		if len(owner) > 128 || strings.ContainsAny(owner, "\n\r") {
			return fmt.Errorf("%w: invalid owner", errBadRequest)
		}

		seed, err := decodeSeedConfig(req.Config)
		if err != nil {
			return err
		}

		net, err := d.ownNetwork()
		if err != nil {
			return err
		}
		src, err := d.source(net)
		if err != nil {
			return err
		}
		image, err := chooseImage(src, d.imageExists)
		if err != nil {
			return err
		}
		// The caller may ask for another image of the same app — the backend
		// with another desktop (Xfce, KDE). An image that does not exist yet
		// is built here, from the template's own image, so asking for a
		// desktop is all it takes (the first time takes a few minutes).
		if want := strings.TrimSpace(req.Image); want != "" {
			if !validImageRef(want) {
				return fmt.Errorf("%w: invalid image reference", errBadRequest)
			}
			if want == kdeImageTag {
				if err := d.ensureKdeImage(image); err != nil {
					return err
				}
			} else if !d.imageExists(want) {
				if err := d.buildImage(want, image, kdeDockerfile); err != nil {
					return err
				}
			}
			image = want
		}

		// Copy-on-write: same image (shared read-only layers) plus a thin
		// per-container write layer. Nothing is copied from disk.
		name := namePrefix + randHex(4)
		ci, err := d.create(src, net, name, owner, image, seed)
		if err != nil {
			return err
		}

		log.Printf("created %s (%s)", name, ci.ID[:12])
		writeOK(w, map[string]any{
			"id":        ci.ID,
			"name":      name,
			"ip":        ci.NetworkSettings.Networks[net.Name].IPAddress,
			"createdAt": time.Now().UnixMilli(),
		})
		return nil
	}
}

// handleList names the disposable containers that exist, so the backend can
// drop the inventory rows of the ones a restart purged (their addresses are
// reused by the next container: a stale row would show another desktop).
func handleList(d *dockerClient) apiHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		var list []struct {
			ID string `json:"Id"`
		}
		filters := `{"label":["` + labelManaged + `=true"]}`
		if err := d.do("GET", "/containers/json?all=1&filters="+url.QueryEscape(filters), nil, &list); err != nil {
			return err
		}
		ids := make([]string, 0, len(list))
		for _, c := range list {
			ids = append(ids, c.ID)
		}
		writeOK(w, map[string]any{"ids": ids})
		return nil
	}
}

func handleDelete(d *dockerClient) apiHandler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id := r.PathValue("id")
		if !containerIDRe.MatchString(id) {
			return fmt.Errorf("%w: invalid container id", errBadRequest)
		}
		ci, err := d.inspectContainer(id)
		if err != nil {
			return fmt.Errorf("%w: %v", errNotFound, err)
		}
		if ci.Config.Labels[labelManaged] != "true" {
			return fmt.Errorf("%w: not a disposable container", errNotFound)
		}
		if err := d.remove(id); err != nil {
			return err
		}
		// The private data volume carries the container's name.
		_ = d.removeVolume(strings.TrimPrefix(ci.Name, "/"))
		log.Printf("destroyed %s", strings.TrimPrefix(ci.Name, "/"))
		writeOK(w, map[string]string{"result": "destroyed"})
		return nil
	}
}
