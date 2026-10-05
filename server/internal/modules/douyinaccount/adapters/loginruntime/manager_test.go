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
