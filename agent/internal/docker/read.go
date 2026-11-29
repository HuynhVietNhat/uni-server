package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/your-org/unified-server/packages/protocol"
)

// Read-only Engine API calls used by the dashboard. They never return
// container environment variables.

// maxResponseBytes bounds every Engine API response the Agent reads.
const maxResponseBytes = 16 << 20

var containerRef = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// ErrNotFound is returned for unknown containers.
var ErrNotFound = &protocol.OperationError{Code: protocol.ErrCodeNotFound, Message: "container not found"}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values, v any) error {
	resp, err := c.get(ctx, path, query)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(v)
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (*http.Response, error) {
	u := "http://docker" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, &protocol.OperationError{Code: protocol.ErrCodeUnavailable, Message: "cannot reach the Docker daemon"}
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		resp.Body.Close()
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &msg)
		return nil, fmt.Errorf("docker: GET %s: %s %s", path, resp.Status, msg.Message)
	}
	return resp, nil
}

// Info returns Engine and host information.
func (c *Client) Info(ctx context.Context) (protocol.DockerInfo, error) {
	var raw struct {
		ServerVersion     string
		OperatingSystem   string
		KernelVersion     string
		Architecture      string
		NCPU              int
		MemTotal          int64
		Driver            string
		CgroupVersion     string
		Containers        int
		ContainersRunning int
		ContainersPaused  int
		ContainersStopped int
		Images            int
	}
	if err := c.getJSON(ctx, "/info", nil, &raw); err != nil {
		return protocol.DockerInfo{}, err
	}
	info := protocol.DockerInfo{
		ServerVersion:     raw.ServerVersion,
		OperatingSystem:   raw.OperatingSystem,
		KernelVersion:     raw.KernelVersion,
		Architecture:      raw.Architecture,
		CPUs:              raw.NCPU,
		MemoryBytes:       raw.MemTotal,
		StorageDriver:     raw.Driver,
		CgroupVersion:     raw.CgroupVersion,
		Containers:        raw.Containers,
		ContainersRunning: raw.ContainersRunning,
		ContainersPaused:  raw.ContainersPaused,
		ContainersStopped: raw.ContainersStopped,
		Images:            raw.Images,
	}
	if v, err := c.Version(ctx); err == nil {
		info.APIVersion = v.APIVersion
	}
	return info, nil
}

type rawContainer struct {
	ID      string `json:"Id"`
	Names   []string
	Image   string
	ImageID string
	Command string
	Created int64
	State   string
	Status  string
	Ports   []struct {
		IP          string
		PrivatePort int
		PublicPort  int
		Type        string
	}
	Labels          map[string]string
	NetworkSettings struct {
		Networks map[string]json.RawMessage
	}
}

// labelPrefixes are the labels worth showing. Others (for example build
// metadata) are dropped to keep the response small.
var labelPrefixes = []string{"com.docker.compose.", "org.opencontainers.image.", "unified-server."}

// ListContainers returns the containers, running only unless all is set.
func (c *Client) ListContainers(ctx context.Context, all bool) ([]protocol.ContainerSummary, error) {
	var raw []rawContainer
	q := url.Values{}
	if all {
		q.Set("all", "1")
	}
	if err := c.getJSON(ctx, "/containers/json", q, &raw); err != nil {
		return nil, err
	}
	out := make([]protocol.ContainerSummary, 0, len(raw))
	for _, r := range raw {
		s := protocol.ContainerSummary{
			ID:             r.ID,
			Name:           containerName(r.Names),
			Image:          r.Image,
			ImageID:        r.ImageID,
			Command:        truncate(r.Command, 200),
			State:          r.State,
			Status:         r.Status,
			CreatedAt:      time.Unix(r.Created, 0).UTC(),
			Ports:          []protocol.ContainerPort{},
			Networks:       []string{},
			ComposeProject: r.Labels["com.docker.compose.project"],
			ComposeService: r.Labels["com.docker.compose.service"],
			Labels:         map[string]string{},
		}
		for _, p := range r.Ports {
			s.Ports = append(s.Ports, protocol.ContainerPort{PrivatePort: p.PrivatePort, PublicPort: p.PublicPort, IP: p.IP, Type: p.Type})
		}
		for name := range r.NetworkSettings.Networks {
			s.Networks = append(s.Networks, name)
		}
		sort.Strings(s.Networks)
		for k, v := range r.Labels {
			for _, prefix := range labelPrefixes {
				if strings.HasPrefix(k, prefix) {
					s.Labels[k] = truncate(v, 200)
				}
			}
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ListNetworks returns the networks with the names of the containers (running
// or not) attached to each.
func (c *Client) ListNetworks(ctx context.Context) ([]protocol.NetworkSummary, error) {
	var raw []struct {
		ID         string `json:"Id"`
		Name       string
		Created    time.Time
		Scope      string
		Driver     string
		Internal   bool
		Attachable bool
		IPAM       struct {
			Config []struct {
				Subnet string
			}
		}
	}
	if err := c.getJSON(ctx, "/networks", nil, &raw); err != nil {
		return nil, err
	}
	// The list endpoint does not include attached containers; derive them
	// from the container list instead of inspecting every network.
	containers, err := c.ListContainers(ctx, true)
	if err != nil {
		return nil, err
	}
	attached := map[string][]string{}
	for _, ctr := range containers {
		for _, n := range ctr.Networks {
			attached[n] = append(attached[n], ctr.Name)
		}
	}
	out := make([]protocol.NetworkSummary, 0, len(raw))
	for _, r := range raw {
		n := protocol.NetworkSummary{
			ID:         r.ID,
			Name:       r.Name,
			Driver:     r.Driver,
			Scope:      r.Scope,
			Internal:   r.Internal,
			Attachable: r.Attachable,
			Subnets:    []string{},
			Containers: attached[r.Name],
			CreatedAt:  r.Created.UTC(),
		}
		if n.Containers == nil {
			n.Containers = []string{}
		}
		sort.Strings(n.Containers)
		for _, cfg := range r.IPAM.Config {
			if cfg.Subnet != "" {
				n.Subnets = append(n.Subnets, cfg.Subnet)
			}
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ContainerLogs returns the last req.Tail lines of a container's output,
// bounded by protocol.MaxLogBytes (the most recent lines are kept).
func (c *Client) ContainerLogs(ctx context.Context, req protocol.ContainerLogsRequest) (protocol.ContainerLogsResult, error) {
	if !containerRef.MatchString(req.Container) {
		return protocol.ContainerLogsResult{}, &protocol.OperationError{Code: protocol.ErrCodeInvalidPayload, Message: "invalid container ID or name"}
	}
	if req.Tail < 1 || req.Tail > protocol.MaxLogLines {
		return protocol.ContainerLogsResult{}, &protocol.OperationError{
			Code: protocol.ErrCodeInvalidPayload, Message: fmt.Sprintf("tail must be between 1 and %d", protocol.MaxLogLines),
		}
	}
	ref := url.PathEscape(req.Container)

	// A container with a TTY has a raw stream; others are multiplexed.
	var inspect struct {
		Config struct{ Tty bool }
	}
	if err := c.getJSON(ctx, "/containers/"+ref+"/json", nil, &inspect); err != nil {
		return protocol.ContainerLogsResult{}, err
	}

	q := url.Values{"stdout": {"1"}, "stderr": {"1"}, "timestamps": {"1"}, "tail": {strconv.Itoa(req.Tail)}}
	if req.Since != nil {
		q.Set("since", strconv.FormatInt(req.Since.Unix(), 10))
	}
	resp, err := c.get(ctx, "/containers/"+ref+"/logs", q)
	if err != nil {
		return protocol.ContainerLogsResult{}, err
	}
	defer resp.Body.Close()
	body := io.LimitReader(resp.Body, maxResponseBytes)

	var lines []protocol.LogLine
	if inspect.Config.Tty {
		lines, err = parseLines(body, "stdout")
	} else {
		lines, err = demultiplex(body)
	}
	if err != nil {
		return protocol.ContainerLogsResult{}, err
	}
	return boundLines(lines), nil
}

// demultiplex parses Docker's multiplexed stream: frames with an 8-byte
// header (stream type, 3 zero bytes, big-endian payload size).
func demultiplex(r io.Reader) ([]protocol.LogLine, error) {
	var out []protocol.LogLine
	partial := map[string]*bytes.Buffer{"stdout": {}, "stderr": {}}
	header := make([]byte, 8)
	for {
		if _, err := io.ReadFull(r, header); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return nil, err
		}
		stream := "stdout"
		if header[0] == 2 {
			stream = "stderr"
		}
		size := binary.BigEndian.Uint32(header[4:])
		payload := make([]byte, size)
		if _, err := io.ReadFull(r, payload); err != nil {
			break // Truncated by the response limit.
		}
		buf := partial[stream]
		buf.Write(payload)
		for {
			line, err := buf.ReadBytes('\n')
			if err != nil {
				// Incomplete line: keep it until the next frame of this stream.
				rest := append([]byte(nil), line...)
				buf.Reset()
				buf.Write(rest)
				break
			}
			out = append(out, parseLine(string(line), stream))
		}
	}
	for stream, buf := range partial {
		if buf.Len() > 0 {
			out = append(out, parseLine(buf.String(), stream))
		}
	}
	// Lines of the two streams are interleaved by time.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out, nil
}

func parseLines(r io.Reader, stream string) ([]protocol.LogLine, error) {
	var out []protocol.LogLine
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for scanner.Scan() {
		out = append(out, parseLine(scanner.Text(), stream))
	}
	return out, scanner.Err()
}

// parseLine splits the RFC 3339 timestamp Docker prepends with timestamps=1.
func parseLine(raw, stream string) protocol.LogLine {
	raw = strings.TrimRight(raw, "\r\n")
	line := protocol.LogLine{Stream: stream, Text: raw}
	if ts, text, ok := strings.Cut(raw, " "); ok {
		if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			line.Time, line.Text = t.UTC(), text
		}
	}
	line.Text = truncate(strings.ToValidUTF8(line.Text, "�"), protocol.MaxLogLineBytes)
	return line
}

// boundLines keeps the most recent lines whose JSON encoding fits in
// protocol.MaxLogBytes, so the result always fits in one WebSocket message.
func boundLines(lines []protocol.LogLine) protocol.ContainerLogsResult {
	total, start := 0, len(lines)
	for start > 0 {
		size := jsonStringLen(lines[start-1].Text) + 80 // stream, time, and field names
		if total+size > protocol.MaxLogBytes {
			break
		}
		total += size
		start--
	}
	if lines == nil {
		lines = []protocol.LogLine{}
	}
	return protocol.ContainerLogsResult{Lines: lines[start:], Truncated: start > 0}
}

func containerName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "/")
}

// truncate cuts s to at most n bytes without splitting a UTF-8 character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// jsonStringLen is the length of s once encoded as a JSON string by
// encoding/json: control characters and <, >, & take 6 bytes (\u001b),
// quotes and backslashes 2. ANSI color codes in logs make this matter.
func jsonStringLen(s string) int {
	n := 2
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\' || c == '\n' || c == '\r' || c == '\t':
			n += 2
		case c < 0x20 || c == '<' || c == '>' || c == '&':
			n += 6
		default:
			n++
		}
	}
	return n
}
