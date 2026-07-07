package portforward

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	DefaultArgoPort = 12358
	PidFileName     = "kubelab-portforward.pid"
)

type Manager struct {
	context   string
	namespace string
	service   string
	localPort int
}

func NewManager(ctx, namespace, service string, localPort int) *Manager {
	return &Manager{
		context:   ctx,
		namespace: namespace,
		service:   service,
		localPort: localPort,
	}
}

func (m *Manager) getPidFilePath() string {
	homeDir, _ := os.UserHomeDir()
	return filepath.Join(homeDir, ".config", "kubelab", PidFileName)
}

func (m *Manager) Start(ctx context.Context, background bool) error {
	if err := m.Stop(); err != nil {
		fmt.Printf("Warning: failed to stop existing port-forward: %v\n", err)
	}

	fmt.Printf("Starting port-forward: localhost:%d -> %s/%s:443\n", m.localPort, m.namespace, m.service)

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.context,
		"port-forward", "-n", m.namespace,
		fmt.Sprintf("svc/%s", m.service),
		fmt.Sprintf("%d:443", m.localPort))

	if background {
		cmd.Stdout = nil
		cmd.Stderr = nil

		if err := cmd.Start(); err != nil {
			return fmt.Errorf("failed to start port-forward: %w", err)
		}

		if err := m.savePid(cmd.Process.Pid); err != nil {
			fmt.Printf("Warning: failed to save PID: %v\n", err)
		}

		fmt.Printf("Port-forward started in background (PID: %d)\n", cmd.Process.Pid)
		fmt.Printf("ArgoCD UI available at: https://localhost:%d\n", m.localPort)
		return nil
	}

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\nStopping port-forward...")
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	}()

	fmt.Printf("ArgoCD UI available at: https://localhost:%d\n", m.localPort)
	fmt.Println("Press Ctrl+C to stop port-forwarding")
	return cmd.Run()
}

func (m *Manager) Stop() error {
	pidFile := m.getPidFilePath()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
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

	if err := process.Kill(); err != nil {
		if !strings.Contains(err.Error(), "process already finished") {
			fmt.Printf("Warning: failed to kill process %d: %v\n", pid, err)
		}
	}

	os.Remove(pidFile)
	return nil
}

func (m *Manager) savePid(pid int) error {
	pidFile := m.getPidFilePath()
	dir := filepath.Dir(pidFile)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	return os.WriteFile(pidFile, []byte(strconv.Itoa(pid)), 0644)
}

func (m *Manager) IsRunning() bool {
	pidFile := m.getPidFilePath()
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return false
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return false
	}

	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}

	err = process.Signal(syscall.Signal(0))
	return err == nil
}
