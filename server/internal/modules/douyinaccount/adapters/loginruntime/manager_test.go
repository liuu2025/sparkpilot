package loginruntime

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestManagerHardLimitsCapacityToSingleSlot(t *testing.T) {
	manager := New(Config{DataDir: t.TempDir(), PublicBaseURL: "http://127.0.0.1", MaxConcurrent: 2})
	first, err := manager.reserve("first")
	if err != nil {
		t.Fatal(err)
	}
	defer manager.release(first)
	if !strings.Contains(first.remoteURL, ":6080/") || !strings.Contains(first.remoteURL, "#password=") {
		t.Fatalf("unexpected public URL: %s", first.remoteURL)
	}
	if _, err = manager.reserve("second"); !errors.Is(err, ErrCapacity) {
		t.Fatal("second runtime reservation exceeded configured capacity")
	}
}

func TestRemoteURLSupportsReverseProxyPathTemplate(t *testing.T) {
	manager := New(Config{DataDir: t.TempDir(), PublicBaseURL: "https://login.example.test/novnc/{port}", MaxConcurrent: 1})
	got := manager.remoteURL(6081, "secret")
	if got != "https://login.example.test/novnc/6081/vnc.html?autoconnect=true&path=novnc%2F6081%2Fwebsockify&resize=scale#password=secret" {
		t.Fatalf("unexpected reverse proxy URL: %s", got)
	}
}

func TestRuntimeProcessesStartAndRelease(t *testing.T) {
	for _, command := range []string{"Xvfb", "x11vnc", "websockify", "xdpyinfo"} {
		if _, err := exec.LookPath(command); err != nil {
			t.Skip("login runtime programs are available in the Docker environment")
		}
	}
	manager := New(Config{
		DataDir:         t.TempDir(),
		PublicBaseURL:   "http://127.0.0.1",
		MaxConcurrent:   1,
		DisplayStart:    180,
		VNCPortStart:    5980,
		WebPortStart:    6180,
		PublicPortStart: 6180,
	})
	first, err := manager.Acquire(context.Background(), "integration-first")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	if _, err = manager.Acquire(context.Background(), "integration-second"); !errors.Is(err, ErrCapacity) {
		t.Fatal("second runtime exceeded configured capacity")
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(6180)), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = connection.Close()
}

func TestRuntimeCanBeReacquiredAfterActiveWebSocketClient(t *testing.T) {
	for _, command := range []string{"Xvfb", "x11vnc", "websockify", "xdpyinfo"} {
		if _, err := exec.LookPath(command); err != nil {
			t.Skip("login runtime programs are available in the Docker environment")
		}
	}
	manager := New(Config{
		DataDir:         t.TempDir(),
		PublicBaseURL:   "http://127.0.0.1",
		MaxConcurrent:   1,
		DisplayStart:    181,
		VNCPortStart:    5981,
		WebPortStart:    6181,
		PublicPortStart: 6181,
	})
	first, err := manager.Acquire(context.Background(), "integration-reuse-first")
	if err != nil {
		t.Fatal(err)
	}
	connection, err := net.DialTimeout("tcp", "127.0.0.1:6181", time.Second)
	if err != nil {
		first.Release()
		t.Fatal(err)
	}
	defer connection.Close()
	_, _ = connection.Write([]byte("GET /websockify HTTP/1.1\r\nHost: 127.0.0.1:6181\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: binary\r\n\r\n"))
	_ = connection.SetReadDeadline(time.Now().Add(time.Second))
	status, _ := bufio.NewReader(connection).ReadString('\n')
	if !strings.Contains(status, "101") {
		first.Release()
		t.Fatalf("websocket handshake failed: %q", status)
	}

	first.Release()
	second, err := manager.Acquire(context.Background(), "integration-reuse-second")
	if err != nil {
		t.Fatalf("runtime port was not reusable after release: %v", err)
	}
	second.Release()
}
