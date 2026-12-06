package main

import (
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

const mappedHost = "fhosts.test"

// helper is a running helper process, driven over native messaging as Firefox drives it.
type helper struct {
	t       *testing.T
	stdin   io.WriteCloser
	replies chan Message
	exited  chan error
}

// helperBinary returns the binary under test: FHOSTS_BIN when set, else a fresh host build.
func helperBinary(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("FHOSTS_BIN"); bin != "" {
		abs, err := filepath.Abs(bin)
		if err != nil {
			t.Fatal(err)
		}
		return abs
	}
	bin := filepath.Join(t.TempDir(), "fhosts-proxy")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v\n%s", err, out)
	}
	return bin
}

func startHelper(t *testing.T) *helper {
	t.Helper()
	cmd := exec.Command(helperBinary(t))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	h := &helper{t: t, stdin: stdin, replies: make(chan Message, 64), exited: make(chan error, 1)}
	go func() {
		reader := newFrameReader(stdout)
		for {
			msg, err := reader()
			if err != nil {
				break
			}
			if msg.Type != "log" {
				h.replies <- msg
			}
		}
		h.exited <- cmd.Wait()
	}()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	return h
}

func newFrameReader(r io.Reader) func() (Message, error) {
	return func() (Message, error) {
		var msg Message
		var length uint32
		if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
			return msg, err
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(r, body); err != nil {
			return msg, err
		}
		return msg, json.Unmarshal(body, &msg)
	}
}

func (h *helper) send(msg Message) {
	h.t.Helper()
	body, err := json.Marshal(msg)
	if err != nil {
		h.t.Fatal(err)
	}
	frame := binary.LittleEndian.AppendUint32(nil, uint32(len(body)))
	if _, err := h.stdin.Write(append(frame, body...)); err != nil {
		h.t.Fatalf("send %q: %v", msg.Action, err)
	}
}

func (h *helper) expect(kind string) Message {
	h.t.Helper()
	select {
	case msg := <-h.replies:
		if msg.Type != kind {
			h.t.Fatalf("got reply %q (%s), want %q", msg.Type, msg.Message, kind)
		}
		return msg
	case <-time.After(15 * time.Second):
		h.t.Fatalf("no %q reply", kind)
		return Message{}
	}
}

// getThroughProxy fetches a mapped hostname via the helper and returns the body.
func getThroughProxy(t *testing.T, server *httptest.Server, proxyPort int) string {
	t.Helper()
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := server.Client().Transport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(proxyPort))})
	if transport.TLSClientConfig != nil {
		// The test certificate is issued for example.com; the dialled name is the mapped one.
		transport.TLSClientConfig.ServerName = "example.com"
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second}

	resp, err := client.Get(target.Scheme + "://" + net.JoinHostPort(mappedHost, target.Port()) + "/")
	if err != nil {
		t.Fatalf("request through helper: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestHelperServesMappedHosts(t *testing.T) {
	reply := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "local") })
	plain := httptest.NewServer(reply)
	defer plain.Close()
	secure := httptest.NewTLSServer(reply)
	defer secure.Close()

	h := startHelper(t)
	h.expect("ready")
	h.send(Message{Action: "ping"})
	h.expect("pong")
	h.send(Message{Action: "start", Mappings: map[string]string{mappedHost: "127.0.0.1"}})
	started := h.expect("started")

	for name, server := range map[string]*httptest.Server{"http": plain, "connect": secure} {
		if got := getThroughProxy(t, server, started.Port); got != "local" {
			t.Errorf("%s through helper: body %q, want %q", name, got, "local")
		}
	}

	h.send(Message{Action: "stop"})
	h.expect("stopped")
	select {
	case err := <-h.exited:
		if err != nil {
			t.Errorf("helper exit: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Error("helper did not exit after stop")
	}
}
