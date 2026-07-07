# kubelab

A CLI tool for managing a local Kubernetes development environment using Kind and vcluster.

## Overview

kubelab automates the setup of a local Kubernetes development environment with:

- **Kind cluster** as the host (`kubelab`)
- **Management vcluster** (`mgmt-cluster`) - hosts ArgoCD and platform tools
- **Workload vcluster** (`workload-cluster`) - for application deployments
- **ArgoCD** - GitOps-based deployment management

## Prerequisites

Ensure the following tools are installed:

- [Docker](https://docs.docker.com/get-docker/)
- [kubectl](https://kubernetes.io/docs/tasks/tools/)
- [kind](https://kind.sigs.k8s.io/docs/user/quick-start/#installation)
- [vcluster](https://www.vcluster.com/docs/getting-started/setup)

## Installation

```bash
go install github.com/TheOpsDev/kubelab@latest
```

Or build from source:

```bash
git clone https://github.com/TheOpsDev/kubelab.git
cd kubelab
go build -o kubelab .
```

## Usage

### Create the Development Environment

```bash
kubelab setup
```

This will:
1. Create a Kind cluster named `kubelab`
2. Create two vclusters: `mgmt-cluster` and `workload-cluster`
3. Install ArgoCD in the management cluster
4. Register the workload cluster with ArgoCD
5. Display ArgoCD credentials

Options:
- `--name, -n` - Custom kind cluster name (default: `kubelab`)
- `--skip-argocd` - Skip ArgoCD installation

### Access ArgoCD UI

Start port-forwarding to access the ArgoCD UI:

```bash
# Foreground (Ctrl+C to stop)
kubelab argo

# Background mode
kubelab argo --background

# Stop background port-forward
kubelab argo --stop

# Show ArgoCD password
kubelab argo --password
```

ArgoCD UI will be available at: https://localhost:12358

Options:
- `--port, -p` - Custom local port (default: `12358`)
- `--background, -b` - Run in background
- `--stop` - Stop background port-forward
- `--password` - Show admin password

### List Virtual Clusters

```bash
kubelab list
```

### Destroy the Environment

```bash
kubelab destroy
```

## Architecture

```
┌─────────────────────────────────────────────────────────┐
│                    Kind Cluster (kubelab)              │
│                                                         │
│  ┌─────────────────────┐    ┌─────────────────────┐    │
│  │    mgmt-cluster     │    │   workload-cluster  │    │
│  │    (vcluster)       │    │     (vcluster)      │    │
│  │                     │    │                     │    │
│  │  ┌───────────────┐  │    │  ┌───────────────┐  │    │
│  │  │    ArgoCD     │  │───▶│  │  Applications │  │    │
│  │  └───────────────┘  │    │  └───────────────┘  │    │
│  │                     │    │                     │    │
│  └─────────────────────┘    └─────────────────────┘    │
│                                                         │
└─────────────────────────────────────────────────────────┘
```

## Troubleshooting

### Check cluster status

```bash
# Kind cluster
kind get clusters
kubectl cluster-info --context kind-kubelab

# Virtual clusters
vcluster list --context kind-kubelab
```

### Connect to a vcluster

```bash
vcluster connect mgmt-cluster --namespace vcluster-mgmt --context kind-kubelab
vcluster connect workload-cluster --namespace vcluster-workload --context kind-kubelab
```

### View ArgoCD logs

```bash
kubectl logs -n argocd -l app.kubernetes.io/name=argocd-server --context <mgmt-context>
```

## License

Released under the [MIT License](LICENSE).
