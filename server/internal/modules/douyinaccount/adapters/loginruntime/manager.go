package loginruntime

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"sparkpilot/server/internal/modules/douyinaccount/application"
)

var ErrCapacity = errors.New("login runtime capacity reached")

const maxConcurrentLoginRuntimes = 1

type Config struct {
	DataDir           string
	PublicBaseURL     string
	MaxConcurrent     int
	DisplayStart      int
	VNCPortStart      int
	WebPortStart      int
	PublicPortStart   int
	NoVNCWebDirectory string
	StartupTimeout    time.Duration
}

type Manager struct {
	config Config
	mu     sync.Mutex
	slots  map[string]*lease
}

type lease struct {
	sessionID string
	slot      int
	display   string
	tempDir   string
	remoteURL string
	password  string
	context   context.Context
	cancel    context.CancelFunc
	commands  []*exec.Cmd
	waits     []<-chan error
	once      sync.Once
}

func New(config Config) *Manager {
	if config.MaxConcurrent != maxConcurrentLoginRuntimes {
		config.MaxConcurrent = maxConcurrentLoginRuntimes
	}
	if config.DisplayStart <= 0 {
		config.DisplayStart = 120
	}
	if config.VNCPortStart <= 0 {
		config.VNCPortStart = 5902
	}
	if config.WebPortStart <= 0 {
		config.WebPortStart = 6082
	}
	if config.PublicPortStart <= 0 {
		config.PublicPortStart = 6080
	}
	if config.NoVNCWebDirectory == "" {
		config.NoVNCWebDirectory = "/usr/share/novnc"
	}
	if config.StartupTimeout <= 0 {
		config.StartupTimeout = 15 * time.Second
	}
	if config.PublicBaseURL == "" {
		config.PublicBaseURL = "http://127.0.0.1"
	}
	return &Manager{config: config, slots: make(map[string]*lease)}
}

func (m *Manager) Acquire(ctx context.Context, sessionID string) (application.LoginRuntime, error) {
	item, err := m.reserve(sessionID)
	if err != nil {
		return application.LoginRuntime{}, err
	}
	startup, cancel := context.WithTimeout(ctx, m.config.StartupTimeout)
	defer cancel()
	if err = m.start(startup, item); err != nil {
		m.release(item)
		return application.LoginRuntime{}, err
	}
	return application.LoginRuntime{
		Display:   item.display,
		RemoteURL: item.remoteURL,
		TempDir:   item.tempDir,
		Release:   func() { m.release(item) },
	}, nil
}

func (m *Manager) reserve(sessionID string) (*lease, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.slots) >= m.config.MaxConcurrent {
		return nil, ErrCapacity
	}
	used := make(map[int]bool, len(m.slots))
	for _, existing := range m.slots {
		used[existing.slot] = true
	}
	slot := -1
	for i := 0; i < m.config.MaxConcurrent; i++ {
		if !used[i] {
			slot = i
			break
		}
	}
	if slot < 0 {
		return nil, ErrCapacity
	}
	tempDir := filepath.Join(m.config.DataDir, "login-runtime", sessionID)
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return nil, fmt.Errorf("create login runtime directory: %w", err)
	}
	password, err := randomPassword()
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return nil, err
	}
	runContext, cancel := context.WithCancel(context.Background())
	item := &lease{
		sessionID: sessionID,
		slot:      slot,
		display:   ":" + strconv.Itoa(m.config.DisplayStart+slot),
		tempDir:   tempDir,
		remoteURL: m.remoteURL(m.config.PublicPortStart+slot, password),
		password:  password,
		context:   runContext,
		cancel:    cancel,
	}
	m.slots[sessionID] = item
	return item, nil
}

func (m *Manager) start(ctx context.Context, item *lease) error {
	if err := prepareDisplay(item.display); err != nil {
		return err
	}
	passwordFile := filepath.Join(item.tempDir, "vnc.pass")
	if output, err := exec.CommandContext(ctx, "x11vnc", "-storepasswd", item.password, passwordFile).CombinedOutput(); err != nil {
		return fmt.Errorf("create login VNC password: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	commands := []*exec.Cmd{
		exec.CommandContext(item.context, "Xvfb", item.display, "-screen", "0", "1365x900x24", "-nolisten", "tcp"),
		exec.CommandContext(
			item.context,
			"x11vnc",
			"-display", item.display,
			"-localhost",
			"-rfbport", strconv.Itoa(m.config.VNCPortStart+item.slot),
			"-forever",
			"-shared",
			"-rfbauth", passwordFile,
			"-noxdamage",
			"-noscrollcopyrect",
			"-nowirecopyrect",
			"-nowireframe",
		),
		exec.CommandContext(item.context, "websockify", "--web="+m.config.NoVNCWebDirectory, strconv.Itoa(m.config.WebPortStart+item.slot), "127.0.0.1:"+strconv.Itoa(m.config.VNCPortStart+item.slot)),
	}
	for index, command := range commands {
		configureProcessGroup(command)
		if err := command.Start(); err != nil {
			return fmt.Errorf("start login runtime process %d: %w", index, err)
		}
		item.commands = append(item.commands, command)
		wait := make(chan error, 1)
		item.waits = append(item.waits, wait)
		go func(cmd *exec.Cmd) { wait <- cmd.Wait() }(command)
		if index == 0 {
			if err := waitDisplay(ctx, item.display); err != nil {
				return err
			}
		}
		if index == 1 {
			if err := waitPort(ctx, m.config.VNCPortStart+item.slot); err != nil {
				return err
			}
		}
	}
	if err := waitPort(ctx, m.config.WebPortStart+item.slot); err != nil {
		return err
	}
	// A previous websockify connection handler can briefly keep the port open
	// after its parent exits. Make sure this session's websockify process did
	// not fail its bind while waitPort was observing that stale listener.
	if err := ensureProcessRunning(ctx, item.waits[len(item.waits)-1], 250*time.Millisecond); err != nil {
		return fmt.Errorf("login remote desktop exited during startup: %w", err)
	}
	return nil
}

func ensureProcessRunning(ctx context.Context, wait <-chan error, stableFor time.Duration) error {
	timer := time.NewTimer(stableFor)
	defer timer.Stop()
	select {
	case err := <-wait:
		if err == nil {
			return errors.New("process exited")
		}
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func prepareDisplay(display string) error {
	probe, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	err := exec.CommandContext(probe, "xdpyinfo", "-display", display).Run()
	cancel()
	if err == nil {
		return fmt.Errorf("login display %s is already in use", display)
	}
	number := strings.TrimPrefix(display, ":")
	if number == "" {
		return fmt.Errorf("invalid login display %q", display)
	}
	_ = os.Remove(filepath.Join("/tmp", ".X"+number+"-lock"))
	_ = os.Remove(filepath.Join("/tmp", ".X11-unix", "X"+number))
	return nil
}

func (m *Manager) release(item *lease) {
	item.once.Do(func() {
		if item.cancel != nil {
			item.cancel()
		}
		for index := len(item.commands) - 1; index >= 0; index-- {
			terminateProcessGroup(item.commands[index])
		}
		_ = os.RemoveAll(item.tempDir)
		m.mu.Lock()
		delete(m.slots, item.sessionID)
		m.mu.Unlock()
	})
}

func (m *Manager) remoteURL(port int, password string) string {
	publicBaseURL := strings.ReplaceAll(m.config.PublicBaseURL, "{port}", strconv.Itoa(port))
	base, err := url.Parse(strings.TrimRight(publicBaseURL, "/"))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return strings.TrimRight(publicBaseURL, "/") + ":" + strconv.Itoa(port) + "/vnc.html?autoconnect=true&resize=scale#password=" + password
	}
	if !strings.Contains(m.config.PublicBaseURL, "{port}") {
		base.Host = net.JoinHostPort(base.Hostname(), strconv.Itoa(port))
	}
	websocketPath := strings.Trim(base.Path, "/")
	base.Path = strings.TrimRight(base.Path, "/") + "/vnc.html"
	query := base.Query()
	query.Set("autoconnect", "true")
	query.Set("resize", "scale")
	if websocketPath != "" {
		query.Set("path", websocketPath+"/websockify")
	}
	base.RawQuery = query.Encode()
	base.Fragment = "password=" + password
	return base.String()
}

func randomPassword() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	data := make([]byte, 8)
	if _, err := rand.Read(data); err != nil {
		return "", fmt.Errorf("generate login VNC password: %w", err)
	}
	for index := range data {
		data[index] = alphabet[int(data[index])%len(alphabet)]
	}
	return string(data), nil
}

func waitDisplay(ctx context.Context, display string) error {
	for {
		probe, cancel := context.WithTimeout(ctx, time.Second)
		err := exec.CommandContext(probe, "xdpyinfo", "-display", display).Run()
		cancel()
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("login display %s did not become ready: %w", display, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func waitPort(ctx context.Context, port int) error {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	for {
		connection, err := net.DialTimeout("tcp", address, 250*time.Millisecond)
		if err == nil {
			_ = connection.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("login runtime port %d did not become ready: %w", port, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}
