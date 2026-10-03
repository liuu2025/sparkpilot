package loginruntime

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestManagerReservesTwoIsolatedSlots(t *testing.T) {
	manager := New(Config{DataDir: t.TempDir(), PublicBaseURL: "http://127.0.0.1", MaxConcurrent: 2})
	first, err := manager.reserve("first")
	if err != nil {
		t.Fatal(err)
	}
	defer manager.release(first)
	second, err := manager.reserve("second")
	if err != nil {
		t.Fatal(err)
	}
	defer manager.release(second)
	if first.display == second.display || first.tempDir == second.tempDir || first.remoteURL == second.remoteURL {
		t.Fatal("login sessions share runtime resources")
	}
	if !strings.Contains(first.remoteURL, ":6080/") || !strings.Contains(second.remoteURL, ":6081/") ||
		!strings.Contains(first.remoteURL, "#password=") || !strings.Contains(second.remoteURL, "#password=") {
		t.Fatalf("unexpected public URLs: %s %s", first.remoteURL, second.remoteURL)
	}
	if _, err = manager.reserve("third"); !errors.Is(err, ErrCapacity) {
		t.Fatal("third runtime reservation exceeded configured capacity")
	}
}

func TestRemoteURLSupportsReverseProxyPathTemplate(t *testing.T) {
	manager := New(Config{DataDir: t.TempDir(), PublicBaseURL: "https://login.example.test/novnc/{port}", MaxConcurrent: 2})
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
		MaxConcurrent:   2,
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
	second, err := manager.Acquire(context.Background(), "integration-second")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	for _, port := range []int{6180, 6181} {
		connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = connection.Close()
	}
}
