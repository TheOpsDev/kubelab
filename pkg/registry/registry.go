package registry

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	Namespace       = "oci-registry"
	ServiceName     = "zot-registry"
	DefaultPort     = 12357
	RegistryPort    = 8443
	HTTPPort        = 80
	DefaultUser     = "admin"
	DefaultPassword = "admin"
)

type Manager struct {
	hostContext string
	port        int
}

func NewManager(hostContext string, port int) *Manager {
	if port == 0 {
		port = DefaultPort
	}
	return &Manager{
		hostContext: hostContext,
		port:        port,
	}
}

func (m *Manager) Deploy(ctx context.Context) error {
	fmt.Println("Deploying OCI registry...")

	nsCmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"create", "namespace", Namespace, "--dry-run=client", "-o", "yaml")
	nsYaml, _ := nsCmd.Output()

	applyNs := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"apply", "--server-side", "-f", "-")
	applyNs.Stdin = strings.NewReader(string(nsYaml))
	if err := applyNs.Run(); err != nil {
		return fmt.Errorf("failed to create namespace: %w", err)
	}

	if err := m.createHTPasswd(ctx); err != nil {
		return fmt.Errorf("failed to create htpasswd secret: %w", err)
	}

	if err := m.createConfigMaps(ctx); err != nil {
		return fmt.Errorf("failed to create config maps: %w", err)
	}

	if err := m.deployRegistry(ctx); err != nil {
		return fmt.Errorf("failed to deploy registry: %w", err)
	}

	if err := m.waitForReady(ctx, 3*time.Minute); err != nil {
		return fmt.Errorf("registry not ready: %w", err)
	}

	fmt.Println("OCI registry deployed successfully")
	return nil
}

func (m *Manager) createHTPasswd(ctx context.Context) error {
	htpasswdCmd := exec.CommandContext(ctx, "htpasswd", "-Bbn", DefaultUser, DefaultPassword)
	htpasswd, err := htpasswdCmd.Output()
	if err != nil {
		htpasswd = []byte("admin:$2y$05$vmiurPmJvHylk78HHFWuMu6N7q0DStRBqM6zfjl7t7.jz3FWAoFCa\n")
	}

	secret := fmt.Sprintf(`apiVersion: v1
kind: Secret
metadata:
  name: zot-htpasswd
  namespace: %s
type: Opaque
stringData:
  htpasswd: |
    %s`, Namespace, strings.TrimSpace(string(htpasswd)))

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"apply", "--server-side", "-f", "-")
	cmd.Stdin = strings.NewReader(secret)
	return cmd.Run()
}

func (m *Manager) createConfigMaps(ctx context.Context) error {
	zotConfig := fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: zot-config
  namespace: %s
data:
  config.json: |
    {
      "storage": {
        "rootDirectory": "/var/lib/registry",
        "gc": true,
        "gcDelay": "1h",
        "gcInterval": "24h"
      },
      "http": {
        "address": "0.0.0.0",
        "port": "%d",
        "tls": {
          "cert": "/etc/zot/certs/tls.crt",
          "key": "/etc/zot/certs/tls.key"
        },
        "auth": {
          "htpasswd": {
            "path": "/etc/zot/htpasswd/htpasswd"
          }
        }
      },
      "log": {
        "level": "info"
      }
    }
`, Namespace, RegistryPort)

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"apply", "--server-side", "-f", "-")
	cmd.Stdin = strings.NewReader(zotConfig)
	if err := cmd.Run(); err != nil {
		return err
	}

	nginxConfig := fmt.Sprintf(`apiVersion: v1
kind: ConfigMap
metadata:
  name: nginx-config
  namespace: %s
data:
  nginx.conf: |
    events {
      worker_connections 1024;
    }
    http {
      upstream zot {
        server 127.0.0.1:%d;
      }
      server {
        listen %d;
        client_max_body_size 0;
        chunked_transfer_encoding on;

        location / {
          proxy_pass https://zot;
          proxy_ssl_verify off;
          proxy_set_header Host $host;
          proxy_set_header X-Real-IP $remote_addr;
          proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
          proxy_set_header X-Forwarded-Proto $scheme;
          proxy_set_header Authorization "Basic YWRtaW46YWRtaW4=";
          proxy_read_timeout 900;
        }
      }
    }
`, Namespace, RegistryPort, HTTPPort)

	cmd = exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"apply", "--server-side", "-f", "-")
	cmd.Stdin = strings.NewReader(nginxConfig)
	return cmd.Run()
}

func (m *Manager) deployRegistry(ctx context.Context) error {
	certCmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"get", "secret", "zot-tls", "-n", Namespace)
	if certCmd.Run() != nil {
		if err := m.createSelfSignedCert(ctx); err != nil {
			return fmt.Errorf("failed to create TLS cert: %w", err)
		}
	}

	deployment := fmt.Sprintf(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: %s
  namespace: %s
spec:
  replicas: 1
  selector:
    matchLabels:
      app: zot-registry
  template:
    metadata:
      labels:
        app: zot-registry
    spec:
      containers:
      - name: zot
        image: ghcr.io/project-zot/zot-linux-amd64:v2.1.2
        args:
        - serve
        - /etc/zot/config.json
        ports:
        - containerPort: %d
          name: https
        volumeMounts:
        - name: config
          mountPath: /etc/zot/config.json
          subPath: config.json
        - name: htpasswd
          mountPath: /etc/zot/htpasswd
        - name: tls
          mountPath: /etc/zot/certs
        - name: data
          mountPath: /var/lib/registry
        resources:
          requests:
            cpu: 100m
            memory: 256Mi
          limits:
            cpu: 500m
            memory: 512Mi
      - name: nginx
        image: nginx:alpine
        ports:
        - containerPort: %d
          name: http
        volumeMounts:
        - name: nginx-config
          mountPath: /etc/nginx/nginx.conf
          subPath: nginx.conf
        resources:
          requests:
            cpu: 50m
            memory: 64Mi
          limits:
            cpu: 100m
            memory: 128Mi
      volumes:
      - name: config
        configMap:
          name: zot-config
      - name: htpasswd
        secret:
          secretName: zot-htpasswd
      - name: tls
        secret:
          secretName: zot-tls
      - name: nginx-config
        configMap:
          name: nginx-config
      - name: data
        emptyDir: {}
---
apiVersion: v1
kind: Service
metadata:
  name: %s
  namespace: %s
spec:
  selector:
    app: zot-registry
  ports:
  - name: https
    port: %d
    targetPort: %d
  - name: http
    port: %d
    targetPort: %d
`, ServiceName, Namespace, RegistryPort, HTTPPort, ServiceName, Namespace, RegistryPort, RegistryPort, HTTPPort, HTTPPort)

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"apply", "--server-side", "-f", "-")
	cmd.Stdin = strings.NewReader(deployment)
	return cmd.Run()
}

func (m *Manager) createSelfSignedCert(ctx context.Context) error {
	tempDir, err := os.MkdirTemp("", "zot-certs")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)

	keyFile := filepath.Join(tempDir, "tls.key")
	certFile := filepath.Join(tempDir, "tls.crt")

	opensslCmd := exec.CommandContext(ctx, "openssl", "req", "-x509", "-newkey", "rsa:4096",
		"-keyout", keyFile, "-out", certFile, "-days", "365", "-nodes",
		"-subj", "/CN=zot-registry/O=kubelab",
		"-addext", "subjectAltName=DNS:zot-registry,DNS:localhost,IP:127.0.0.1")

	if err := opensslCmd.Run(); err != nil {
		return fmt.Errorf("failed to generate certificate: %w", err)
	}

	createSecretCmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"create", "secret", "tls", "zot-tls",
		"--cert", certFile, "--key", keyFile,
		"-n", Namespace)

	return createSecretCmd.Run()
}

func (m *Manager) waitForReady(ctx context.Context, timeout time.Duration) error {
	fmt.Println("Waiting for OCI registry to be ready...")
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
			"get", "deployment", ServiceName, "-n", Namespace,
			"-o", "jsonpath={.status.readyReplicas}")
		output, err := cmd.Output()
		if err == nil && strings.TrimSpace(string(output)) == "1" {
			fmt.Println("OCI registry is ready")
			return nil
		}
		time.Sleep(5 * time.Second)
	}

	return fmt.Errorf("timeout waiting for registry")
}

func (m *Manager) IsDeployed(ctx context.Context) (bool, error) {
	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"get", "deployment", ServiceName, "-n", Namespace)
	return cmd.Run() == nil, nil
}

func (m *Manager) Delete(ctx context.Context) error {
	fmt.Println("Deleting OCI registry...")

	cmd := exec.CommandContext(ctx, "kubectl", "--context", m.hostContext,
		"delete", "namespace", Namespace, "--ignore-not-found")

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to delete registry: %w", err)
	}

	fmt.Println("OCI registry deleted")
	return nil
}

func (m *Manager) GetLocalURL() string {
	return fmt.Sprintf("localhost:%d", m.port)
}

func (m *Manager) GetClusterURL() string {
	return fmt.Sprintf("%s.%s.svc:%d", ServiceName, Namespace, HTTPPort)
}

func (m *Manager) GetPort() int {
	return m.port
}
