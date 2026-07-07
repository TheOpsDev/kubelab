package registry

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	PidFileName = "registry-portforward.pid"
)

func (m *Manager) StartPortForward(ctx context.Context, background bool) error {
	if running, _ := m.IsPortForwardRunning(); running {
		fmt.Printf("Port-forward already running on localhost:%d\n", m.port)
		return nil
	}

	fmt.Printf("Starting port-forward to OCI registry on localhost:%d...\n", m.port)

	if background {
		return m.startBackgroundPortForward(ctx)
	}

	return m.startForegroundPortForward(ctx)
}

func (m *Manager) startForegroundPortForward(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"port-forward", "-n", Namespace,
		fmt.Sprintf("svc/%s", ServiceName),
		fmt.Sprintf("%d:%d", m.port, HTTPPort))

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

func (m *Manager) startBackgroundPortForward(ctx context.Context) error {
	cmd := exec.Command("kubectl", "--context", m.hostContext,
		"port-forward", "-n", Namespace,
		fmt.Sprintf("svc/%s", ServiceName),
		fmt.Sprintf("%d:%d", m.port, HTTPPort))

	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start port-forward: %w", err)
	}

	if err := m.savePid(cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		return fmt.Errorf("failed to save pid: %w", err)
	}

	time.Sleep(2 * time.Second)

	if running, _ := m.IsPortForwardRunning(); !running {
		return fmt.Errorf("port-forward process died unexpectedly")
	}

	fmt.Printf("Port-forward started in background (PID: %d)\n", cmd.Process.Pid)
	fmt.Printf("Registry available at: oci://%s\n", m.GetLocalURL())
	return nil
}

func (m *Manager) StopPortForward() error {
	pidFile := m.getPidFilePath()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return nil
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		os.Remove(pidFile)
		return nil
	}

	process, err := os.FindProcess(pid)
	if err != nil {
		os.Remove(pidFile)
		return nil
	}

	if err := process.Signal(syscall.SIGTERM); err != nil {
		process.Kill()
	}

	os.Remove(pidFile)
	fmt.Println("Port-forward stopped")
	return nil
}

func (m *Manager) IsPortForwardRunning() (bool, error) {
	pidFile := m.getPidFilePath()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return false, nil
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return false, nil
	}

	process, err := os.FindProcess(pid)
	if err != nil {
		return false, nil
	}

	err = process.Signal(syscall.Signal(0))
	return err == nil, nil
}

func (m *Manager) getPidFilePath() string {
	homeDir, _ := os.UserHomeDir()
	return filepath.Join(homeDir, ".kubelab", PidFileName)
}

func (m *Manager) savePid(pid int) error {
	pidFile := m.getPidFilePath()
	dir := filepath.Dir(pidFile)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return os.WriteFile(pidFile, []byte(strconv.Itoa(pid)), 0644)
}

func (m *Manager) EnsurePortForward(ctx context.Context) error {
	running, _ := m.IsPortForwardRunning()
	if running {
		return nil
	}

	return m.StartPortForward(ctx, true)
}
