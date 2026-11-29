package docker

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/your-org/unified-server/packages/protocol"
)

func frame(stream byte, payload string) []byte {
	h := make([]byte, 8)
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(payload)))
	return append(h, payload...)
}

func TestDemultiplexJoinsLinesSplitAcrossFrames(t *testing.T) {
	var buf bytes.Buffer
	buf.Write(frame(1, "2026-11-28T10:00:00.000000001Z hello "))
	buf.Write(frame(2, "2026-11-28T10:00:00.5Z oops\n"))
	buf.Write(frame(1, "world\n2026-11-28T10:00:01Z second\n"))

	lines, err := demultiplex(&buf)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, l := range lines {
		got = append(got, l.Stream+":"+l.Text)
	}
	want := "stdout:hello world|stderr:oops|stdout:second"
	if strings.Join(got, "|") != want {
		t.Errorf("lines = %v, want %s", got, want)
	}
}

func TestBoundLinesKeepsMostRecent(t *testing.T) {
	big := strings.Repeat("x", 100<<10)
	var lines []protocol.LogLine
	for i := 0; i < 10; i++ {
		lines = append(lines, protocol.LogLine{Text: big + string(rune('0'+i))})
	}
	res := boundLines(lines)
	if !res.Truncated || len(res.Lines) == 0 || len(res.Lines) == 10 {
		t.Fatalf("truncated=%v len=%d; want some lines dropped", res.Truncated, len(res.Lines))
	}
	if last := res.Lines[len(res.Lines)-1].Text; !strings.HasSuffix(last, "9") {
		t.Error("the most recent line was dropped")
	}
}

func TestParseLineTruncatesLongLines(t *testing.T) {
	l := parseLine("2026-11-28T10:00:00Z "+strings.Repeat("é", protocol.MaxLogLineBytes), "stdout")
	if len(l.Text) > protocol.MaxLogLineBytes+len("…") || !strings.HasSuffix(l.Text, "…") {
		t.Errorf("line of %d bytes was not truncated", len(l.Text))
	}
}

// fakeDocker serves canned Engine API responses on a Unix socket.
func fakeDocker(t *testing.T, routes map[string]string) *Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "dk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			http.Error(w, `{"message":"No such container"}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return New(socket)
}

func TestListContainersDropsEnvAndUnlistedLabels(t *testing.T) {
	c := fakeDocker(t, map[string]string{"/containers/json": `[{
		"Id":"abc123","Names":["/web"],"Image":"nginx:1.27","State":"running","Status":"Up 2 hours","Created":1764300000,
		"Ports":[{"PrivatePort":80,"PublicPort":8080,"IP":"0.0.0.0","Type":"tcp"}],
		"Labels":{"com.docker.compose.project":"shop","com.docker.compose.service":"web","secret.token":"s3cr3t"},
		"Config":{"Env":["DB_PASSWORD=hunter2"]},
		"NetworkSettings":{"Networks":{"shop_default":{},"bridge":{}}}}]`})

	got, err := c.ListContainers(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "web" || got[0].ComposeProject != "shop" || got[0].Ports[0].PublicPort != 8080 {
		t.Fatalf("got %+v", got)
	}
	if strings.Join(got[0].Networks, ",") != "bridge,shop_default" {
		t.Errorf("networks = %v", got[0].Networks)
	}
	if _, ok := got[0].Labels["secret.token"]; ok {
		t.Error("an unlisted label was returned")
	}
}

func TestContainerLogsValidatesInputAndMapsNotFound(t *testing.T) {
	c := fakeDocker(t, map[string]string{})
	for _, bad := range []protocol.ContainerLogsRequest{
		{Container: "../../etc/passwd", Tail: 10},
		{Container: "web", Tail: 0},
		{Container: "web", Tail: protocol.MaxLogLines + 1},
	} {
		var opErr *protocol.OperationError
		if _, err := c.ContainerLogs(context.Background(), bad); !errors.As(err, &opErr) || opErr.Code != protocol.ErrCodeInvalidPayload {
			t.Errorf("%+v: err = %v, want INVALID_PAYLOAD", bad, err)
		}
	}
	if _, err := c.ContainerLogs(context.Background(), protocol.ContainerLogsRequest{Container: "missing", Tail: 10}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown container: err = %v, want ErrNotFound", err)
	}
}

func TestContainerLogsReadsMultiplexedStream(t *testing.T) {
	logs := string(frame(1, "2026-11-28T10:00:00Z started\n")) + string(frame(2, "2026-11-28T10:00:01Z warning\n"))
	c := fakeDocker(t, map[string]string{
		"/containers/web/json": `{"Config":{"Tty":false}}`,
		"/containers/web/logs": logs,
	})
	res, err := c.ContainerLogs(context.Background(), protocol.ContainerLogsRequest{Container: "web", Tail: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) != 2 || res.Lines[1].Stream != "stderr" || res.Lines[1].Text != "warning" {
		t.Errorf("lines = %+v", res.Lines)
	}
}

func TestJSONStringLenMatchesEncodingJSON(t *testing.T) {
	for _, s := range []string{"plain", "\x1b[31mred\x1b[0m", `<b>"q"\</b>`, "tab\tnew\nline", "é☃"} {
		raw, _ := json.Marshal(s)
		if got := jsonStringLen(s); got != len(raw) {
			t.Errorf("jsonStringLen(%q) = %d, encoding/json produces %d", s, got, len(raw))
		}
	}
}

func TestBoundLinesFitsANSIHeavyLogs(t *testing.T) {
	ansi := strings.Repeat("\x1b", protocol.MaxLogLineBytes)
	var lines []protocol.LogLine
	for i := 0; i < protocol.MaxLogLines; i++ {
		lines = append(lines, protocol.LogLine{Stream: "stdout", Text: ansi})
	}
	raw, _ := json.Marshal(boundLines(lines))
	if len(raw) > protocol.MaxLogBytes+1024 {
		t.Errorf("encoded result is %d bytes, over the %d limit", len(raw), protocol.MaxLogBytes)
	}
}
