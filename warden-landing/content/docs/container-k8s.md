# Warden Container & Kubernetes Mode

Turn one `policy.yaml` into Docker hardening flags or Kubernetes
SecurityContext and NetworkPolicy manifests. This reuses the policy you
tested locally; it does not add a second permission system.

> Warden's sandbox still runs your tool. A rendered container or manifest is a
> deployment configuration, not a substitute for `warden run`.

## Quick start

Given a policy like this:

```yaml
command: ["node", "/app/server.js"]
filesystem:
  read: ["/app", "/usr/lib", "/lib"]
  write: ["/tmp", "/app/logs"]
network:
  allow: ["api.github.com"]
env:
  allow: ["NODE_ENV", "GITHUB_TOKEN"]
limits:
  memory_mb: 512
```

Generate either output:

```bash
# Docker run command
warden k8s docker --policy container-policy.yaml --image myapp:latest

# Deployment + NetworkPolicy + SeccompProfile
warden k8s render --policy container-policy.yaml --image myapp:latest
```

## What translates

| Policy | Docker | Kubernetes |
|---|---|---|
| `filesystem.read: ["/app"]` | `-v /app:/app:ro` | `hostPath` volume, `readOnly: true` |
| `filesystem.write: ["/tmp"]` | `--tmpfs /tmp` | `emptyDir` with memory medium |
| `filesystem.write: ["/data"]` | `-v /data:/data` | `hostPath` volume, writable |
| `network.allow: []` | `--network none` | `NetworkPolicy` with no egress |
| `network.allow: [...]` | `--network bridge` | port-based egress rules (see limits) |
| `env.allow: ["NODE_ENV"]` | not emitted | `env` entry; inject the value separately |
| `limits.memory_mb: 512` | `--memory 512m` | `resources.limits.memory: 512Mi` |
| `limits.timeout_s: 300` | not emitted | not emitted; enforce outside the manifest |

## Generated security controls

Docker commands include:

```text
--read-only                              read-only root filesystem
--security-opt no-new-privileges:true    no privilege escalation
--cap-drop ALL                           drop all capabilities
--tmpfs /tmp:rw,noexec,nosuid,nodev      safe temporary storage
--memory 512m                            memory cap
--network none                           only when network.allow is empty
```

No `--user` flag is generated today. Build the image with a non-root `USER`.

Kubernetes output sets:

```yaml
securityContext:
  runAsNonRoot: true
  readOnlyRootFilesystem: true
  allowPrivilegeEscalation: false
  capabilities:
    drop: ["ALL"]
  seccompProfile:
    type: RuntimeDefault
```

## Commands

```bash
warden k8s render --policy policy.yaml --image myapp:latest
  --namespace <ns>      namespace (default: default)
  --output <file>       output file (default: stdout)
  --platform <target>   kubernetes | openshift

warden k8s docker --policy policy.yaml --image myapp:latest
  --platform <target>   docker | podman

warden k8s validate --policy policy.yaml
```

`render` emits a Deployment, NetworkPolicy and SeccompProfile. `validate`
flags FQDN rules, wildcard paths, limit recommendations and MCP configuration
conflicts before you deploy.

## Limits and workarounds

- **FQDN egress.** Kubernetes NetworkPolicy matches IP/CIDR, not hostnames.
  The generated policy opens ports 80/443/53. Use Cilium `toFQDNs`, Istio
  `ServiceEntry`, or a resolved IP range when you need hostname rules.
- **Timeouts.** Neither Docker nor Kubernetes output enforces
  `limits.timeout_s`. Wrap the entrypoint in `timeout`, or enforce it in the
  runner.
- **Environment values.** Only names are emitted. Use a Kubernetes `Secret`
  with `envFrom`/`secretKeyRef`; Docker output does not inject variables.
- **Volumes.** Explicit paths only; wildcards are not supported. Use an
  initContainer when a directory must exist first.
- **Helm.** Not implemented. Vendor the rendered YAML into your own chart.

Before applying, run `kubectl --dry-run=server apply -f manifests.yaml` and a
policy scanner such as `kubesec` or `kube-score`.

## Troubleshooting

| Symptom | Check |
|---|---|
| Pod fails with `permission denied` | `runAsNonRoot` needs a matching `USER` in the image |
| Egress blocked unexpectedly | `kubectl describe networkpolicy <name>`; add the required CIDR/ports |
| Volume mount fails | The `hostPath` exists on the node and the pod can read it |

Verify the result:

```bash
kubectl get pod <pod> -o jsonpath='{.spec.securityContext}'
kubectl exec <pod> -- grep Cap /proc/self/status
kubectl exec <pod> -- touch /test-write   # should fail with a read-only root
```

## Related

- [Policy schema](schema.md)
- [Security model](security.md)
- [Example policies](examples.md)
- [CI integration](https://github.com/Prof-bilal/Warden/blob/main/.github/actions/warden-action/docs/ci-integration.md)
