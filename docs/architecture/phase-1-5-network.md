# Phase 1.5: Network & Ingress

> Status: Planned — not yet implemented  
> Networking workstream: N0 — Foundation  
> Last updated: 2026-11-30  
> Scope: Single-VPS networking foundation, designed to evolve into Full Networking.

## 1. Goal

Deliver the networking foundation for a single VPS:

- Discover the Linux host network without changing it.
- Manage Docker networks per application/environment.
- Isolate applications and environments.
- Prevent application containers from exposing arbitrary host ports.
- Run Traefik as the managed ingress for domains and HTTPS.
- Provide basic connectivity diagnostics.
- Establish the IPAM and ownership model needed by future multi-VPS networking.

**MVP outcome:** applications deployed on one VPS can serve configured domains over HTTPS while application networks remain isolated. The Agent does not arbitrarily modify the VPS's existing host IP, gateway or routing configuration.

## 2. Full Networking direction

Phase 1.5 implements the single-VPS foundation. The longer-term Unified Server networking scope is:

1. **Host Networking** — Linux interfaces, addresses, routes, DNS, firewall visibility and connectivity.
2. **Docker Networking** — bridge networks, IP allocation, application/environment isolation and ingress.
3. **Multi-VPS Networking** — provider private networks and VPN overlay between servers.
4. **Application Connectivity** — explicit service-to-service connectivity across applications and servers.

The Control Plane owns desired state, authorization, IPAM and orchestration. Each VPS Agent discovers actual local state, validates operations, applies supported changes and reconciles drift. The Control Plane is not in the data path: traffic between VPSs must flow over provider private networking or an overlay, not through the Control Plane.

Future networking milestones:

| Milestone | Scope | Status |
|---|---|---|
| N0 — Foundation | Host discovery, Docker network lifecycle, IPAM foundation, ingress, port protection and diagnostics | **This document / Phase 1.5** |
| N1 — Host Firewall | Host firewall inventory, policy model, controlled mutation, safe apply and rollback | Future |
| N2 — Provider Private Networking | Provider adapters, private network discovery/provisioning, private IP and connectivity checks | Future |
| N3 — WireGuard Overlay | Overlay IPAM, Agent-generated keys, peers, routes, NAT behavior, relay fallback and health | Future |
| N4 — Application Connectivity | Service discovery, explicit service exports, ACL, cross-VPS service connections and topology | Future |

WireGuard private keys must remain on the Agent host. Provider private networking and WireGuard are separate backends behind a common network abstraction. IPAM must validate allocations against host routes, Docker networks and known provider/overlay ranges. These future capabilities are architectural direction only; they are not N0 implementation requirements.

## 4. Relationship to product phases

This document defines the N0 networking workstream. It does not redefine the overall product roadmap.

```mermaid
flowchart LR
    P1A["Phase 1 slice A<br/>Deploy container"] --> N0["Networking N0<br/>Phase 1.5"]
    P1A --> P1B["Phase 1 slice B<br/>GitHub + build"]
    N0 --> P2["Product Phase 2<br/>Compose / multi-target foundations"]
    P1B --> P2
    N0 --> N1["Networking N1<br/>Host Firewall"]
    N1 --> N2["Networking N2<br/>Provider Private Network"]
    N2 --> N3["Networking N3<br/>WireGuard Overlay"]
    N3 --> N4["Networking N4<br/>Application Connectivity"]
```

Phase 1.5 can run in parallel with Phase 1 slice B because it requires only the ability to deploy a container from Phase 1 slice A.

## 3. Scope

| Area | Included in N0 | Explicitly deferred |
|---|---|---|
| Host network | Read-only discovery of interfaces, IPs, routes, DNS and listening ports | Changing IP, gateway, default route or DNS |
| Host firewall | Detect/inspect backend where feasible; document safe baseline | General firewall rule mutation (N1) |
| Docker network | Agent-managed networks, isolation, subnet pool and cleanup | Cross-VPS container routing |
| Ingress | Agent-managed Traefik, domain routing, HTTPS HTTP-01 | Managed tunnel for servers behind NAT |
| Port protection | Block arbitrary application host-port publishing | General-purpose port-forwarding UI |
| Multi-VPS | Inventory fields and architecture compatibility only | Provider private network (N2), WireGuard (N3) |
| Diagnostics | Internet, DNS, Control Plane and registry checks | Advanced flow telemetry |

## 5. Existing implementation status

| Item | Status |
|---|---|
| `docker.list_networks` / Networks tab | Implemented |
| `policy.yaml` blocks host network, host PID/IPC and Docker socket | Implemented |
| Host network discovery | To implement |
| Agent-created Docker networks per environment | To implement |
| Docker subnet allocation and overlap detection | To implement |
| Traefik lifecycle and domain routing | To implement |
| HTTPS / HTTP-01 | To implement |
| Application host-port protection | To implement |
| Connectivity diagnostics | To implement |

## 6. Host Network Discovery

The Agent reports the host network state without changing it.

### 5.1. Data to discover

| Data | Examples |
|---|---|
| Interfaces | `eth0`, `ens18`, `lo` |
| Interface state | UP/DOWN, MTU, MAC, type |
| Addresses | IPv4/IPv6, prefix, interface |
| Default gateway | Next hop and interface |
| Routes | Destination, gateway, interface, metric |
| DNS | Resolver configuration and lookup result |
| Listening ports | TCP/UDP, local bind address, process if available |
| Firewall | Detected backend and read-only status where feasible |

### 5.2. Public and private IP semantics

Do not treat a single IP field as the server's public address.

Represent separately:
- Provider/interface-assigned addresses.
- Private addresses.
- Externally observed egress address, obtained from a trusted discovery endpoint if configured.
- Whether the server is known to be behind NAT.
- Source and timestamp of the observation.

An externally observed egress IP does not prove that inbound connections can reach the VPS.

### 5.3. Connectivity checks

The Agent should be able to check:
- DNS resolution.
- Outbound Internet connectivity.
- Control Plane connectivity.
- Container registry connectivity.
- Configured service endpoints when applicable.

Host networking mutation is out of scope for N0. In particular, do not modify `/etc/netplan`, NetworkManager, systemd-networkd, default routes or host interface addresses.

## 7. Docker Network Management

### 6.1. Network model

Each application environment receives two managed Docker bridge networks:

| Network | Members | Purpose |
|---|---|---|
| `us-<app>-<env>` | All services in the application environment | Internal service-to-service traffic |
| `us-<app>-<env>-ingress` | Traefik and only services with configured domains | Traffic from Traefik to explicitly exposed services |

Example:

```mermaid
flowchart TB
    Internet(("Internet")) -->|"80 / 443"| Traefik["us-traefik"]

    subgraph VPS["VPS"]
        subgraph AppA["us-shop-prod"]
            WebA["shop/web"]
            WorkerA["shop/worker"]
            RedisA["shop/redis"]
        end

        subgraph IngressA["us-shop-prod-ingress"]
            ProxyA["Traefik interface"]
            WebA2["shop/web interface"]
        end

        subgraph AppB["us-blog-prod"]
            WebB["blog/web"]
            DBB["blog/postgres"]
        end

        subgraph IngressB["us-blog-prod-ingress"]
            ProxyB["Traefik interface"]
            WebB2["blog/web interface"]
        end
    end

    Traefik --- ProxyA
    Traefik --- ProxyB
    WebA --- RedisA
    WorkerA --- RedisA
    WebB --- DBB
```

The diagram shows logical network membership; the application service is attached to its app network and, only when it has a domain, to its ingress network.

### 6.2. Isolation rules

- App A and App B do not share application networks.
- A service can resolve other services on its own application network using Docker DNS.
- Database services do not join ingress by default.
- Only services with an explicitly configured domain join the corresponding ingress network.
- Application containers do not publish host ports by default.
- Traefik is the only managed system container allowed to bind public ports 80/443.
- Docker network isolation is not a complete security boundary against privileged containers or host-level compromise.

### 6.3. Names and labels

```text
Network names:
  us-<app-slug>-<env-slug>
  us-<app-slug>-<env-slug>-ingress

Required labels:
  unified-server.managed=true
  unified-server.application=<application_id>
  unified-server.environment=<environment_id>
  unified-server.network-role=app|ingress
```

Agent may modify or delete a network only when:
- The name follows the Unified Server managed naming convention; and
- The network has `unified-server.managed=true`.

Networks created manually by the user are visible but read-only.

For Compose deployments, Agent configures the managed networks as external networks rather than allowing Compose to create an uncontrolled default network.

### 6.4. Lifecycle

```mermaid
sequenceDiagram
    participant CP as Control Plane
    participant AG as Agent
    participant D as Docker

    CP->>AG: service.deploy with app/environment identity
    AG->>D: inspect managed app network
    alt Network does not exist
        AG->>D: create bridge network with labels and allocated subnet
    end
    opt Service has a domain
        AG->>D: ensure ingress network
        AG->>D: connect Traefik and service to ingress network
    end
    AG->>D: create/update container on required networks
    AG-->>CP: deployment and network result

    CP->>AG: service.retire
    AG->>D: remove containers and inspect network usage
    AG->>D: remove managed network only when unused
```

- Networks are created implicitly during deployment; no arbitrary `network.create` API operation is exposed in N0.
- Cleanup must verify labels, ownership, environment lifecycle and connected containers.
- Reconciliation in a later product phase can clean orphaned managed networks.
- Do not delete user-created networks.

### 6.5. IP allocation

Example default Docker pool: `10.201.0.0/16`, divided into `/24` subnets.

This is configurable and must not be hardcoded.

Before creating a network, Agent checks for overlap with:
- Host interfaces and routes.
- Existing Docker networks.
- Known provider/private network ranges.
- Other allocations reported by Control Plane.

If an overlap is detected, fail with a clear diagnostic. Do not silently change Docker daemon configuration. Document `default-address-pools` for Docker networks not managed by Unified Server.

## 8. Host Port Protection

Docker can program packet-filter rules independently of UFW. A published Docker port may be reachable even when a user expects UFW to block it. Therefore N0 must not rely on UFW alone to prevent accidental exposure.

| Rule | Enforcement |
|---|---|
| Application containers cannot publish host ports by default | Control Plane validation and Agent policy |
| Host networking disabled | Existing `allow_host_network: false` policy |
| Docker socket not mounted into application containers | Existing policy |
| Explicit port exception | Requires explicit policy/approval and specific bind address |
| Traefik may bind 80/443 | Dedicated Agent-controlled `proxy.ensure` path only |
| Agent itself does not open an inbound listener | Preserve current Agent connectivity model |

Suggested policy fields:

```yaml
allow_host_ports: false

allowed_host_port_bindings: []
```

Exceptions must not be used as a shortcut for exposing databases publicly. If a service needs private access, wait for the appropriate private-network milestone or use a provider-supported private network with explicit firewall policy.

## 9. Ingress: Traefik

### 8.1. Serve domains

Each server has a `Serve domains` setting.

When enabled:
1. Control Plane verifies the server is eligible (not marked behind NAT for direct HTTP-01 ingress).
2. Control Plane sends `proxy.ensure` with the ACME email.
3. Agent checks whether host ports 80/443 are already occupied.
4. If a port conflict exists, Agent returns `PORT_CONFLICT` and does not stop the existing service.
5. Agent runs the pinned Traefik image and binds 80/443.
6. Agent reports proxy health.

Security requirements:
- Traefik image digest is pinned in the signed Agent release, not supplied freely by Control Plane.
- `proxy.ensure` is a dedicated operation; ordinary `service.deploy` cannot use its privileged port-binding exception.
- Traefik does not mount Docker socket.
- Traefik reads generated configuration from a read-only mount.
- Agent owns the Traefik lifecycle and configuration generation.

When disabling `Serve domains`, retain ACME state to avoid unnecessary certificate re-issuance. Do not disable while active domains still depend on the proxy.

### 8.2. Dynamic route configuration

Control Plane sends structured route data, not raw YAML.

Example operation payload:

```json
{
  "operation": "proxy.apply_routes",
  "environment_id": "env_123",
  "routes": [
    {
      "hostname": "shop.example.com",
      "service": "shop-web",
      "port": 3000
    }
  ]
}
```

Agent validates the target service and generates Traefik configuration.

- Use one generated dynamic configuration file per environment.
- Write to a temporary file and atomically rename.
- Traefik uses the file provider.
- Agent-generated static configuration defines entrypoints, HTTP-to-HTTPS redirect and ACME resolver.
- Store `acme.json` in Agent state with restrictive permissions (0600).

### 8.3. DNS and HTTPS

For the N0 single-target HTTP-01 flow:
1. User adds hostname, service and port.
2. Control Plane verifies hostname uniqueness and that `Serve domains` is enabled.
3. DNS A/AAAA records are checked against the target's reachable public address.
4. Only after DNS validation does Agent apply the route and Traefik perform HTTP-01.
5. Agent reports certificate status and expiry metadata.

Do not request a certificate when DNS is known to point to the wrong target. DNS-01 and multi-target domain behavior are deferred.

### 8.4. NAT limitation

A VPS behind NAT cannot receive HTTP-01 traffic directly unless the NAT/provider forwards inbound 80/443 to it.

N0 does not provide a managed tunnel. The UI must explain this limitation rather than implying that an outbound Agent connection makes inbound domain traffic possible.

## 10. Firewall and installation guidance

N0 documents the recommended baseline but does not take over general host firewall management.

Example for a directly reachable VPS:

```text
Inbound:
  TCP 22       SSH administration (restrict source IP)
  TCP 80       only when Serve domains is enabled
  TCP 443      only when Serve domains is enabled

Outbound:
  TCP 443      Control Plane / Agent Gateway (as configured)
  TCP 443      container registry (as configured)
  DNS          configured resolver
```

A server behind NAT may require no inbound port for Agent management, but it cannot serve public domains directly without an inbound path or tunnel.

Add documentation to the Agent installation guide covering:
- Provider firewall vs host firewall.
- SSH source-IP restriction.
- Docker and UFW interaction.
- Direct public IP vs NAT.
- Required outbound connectivity.
- Port conflict troubleshooting.

## 11. Multi-VPS boundary

N0 does not implement private networking between VPSs.

For the current MVP:
- Each target remains an independent deployment target.
- Do not imply that Docker bridge networks span VPSs.
- Do not expose database ports publicly as a substitute for private networking.
- Users may use provider private networking or a separately managed VPN outside Unified Server, with explicit firewall restrictions.
- Provider private-network management belongs to N2.
- Unified Server-managed WireGuard overlay belongs to N3.

## 12. Protocol and code changes

| Area | Change |
|---|---|
| Protocol | Add typed `proxy.ensure`, `proxy.remove`, `proxy.apply_routes` operations |
| Deploy payload | Include application/environment network intent, not arbitrary Docker network settings |
| Network summary | Include managed role, subnet, gateway and connected-container summary |
| Heartbeat | Report proxy health, certificate metadata and host network discovery timestamp |
| Agent Docker module | `EnsureNetwork`, `InspectNetwork`, `RemoveNetworkIfUnused`, overlap checks |
| Agent discovery | Interfaces, addresses, routes, DNS, listening ports and connectivity checks |
| Agent proxy module | Traefik lifecycle, pinned image, config generation and atomic writes |
| Agent policy | `allow_host_ports`, `allowed_host_port_bindings` |
| Agent config | Configurable Docker network pool |
| API | Server domain management, DNS verification and proxy status |
| Dashboard | Host Network, Docker Networks, Serve domains and Domains views |
| Documentation | Host network, provider firewall, host firewall and NAT guidance |

## 13. Implementation order

1. Add host network discovery and a read-only inventory API.
2. Add configurable Docker network pool and overlap detection.
3. Add Agent policy for host-port restrictions.
4. Implement `EnsureNetwork` and attach services during deployment.
5. Implement safe network cleanup.
6. Implement `proxy.ensure` and `proxy.remove`.
7. Implement ingress network membership and `proxy.apply_routes`.
8. Implement domain validation, DNS checks and HTTP-01.
9. Add Dashboard views and installation documentation.
10. Add connectivity diagnostics and acceptance tests.

## 14. Acceptance criteria

| Requirement | Test |
|---|---|
| Host discovery is read-only | Compare interface, address and route state before/after discovery |
| Public/private/egress IP semantics are distinct | Test a direct-public VPS and a NAT-backed VPS |
| Interfaces, routes and DNS are visible | Compare Agent report with Linux tools |
| Connectivity failures are diagnosable | Simulate DNS and registry endpoint failure |
| Docker networks are managed per environment | Deploy two applications and inspect network membership |
| Cross-app isolation | From App A, verify App B private services are not reachable |
| Database is not on ingress | Inspect network membership |
| Arbitrary host-port publish is rejected | API validation and direct Agent operation tests |
| Traefik is the only managed public 80/443 binder | Inspect listening sockets and container bindings |
| Existing Nginx is not stopped on conflict | Occupy port 80, enable Serve domains and verify Nginx remains running |
| HTTPS works | Domain returns expected response with valid certificate |
| Wrong DNS does not trigger ACME request | Point hostname elsewhere and verify validation fails first |
| Managed network cleanup is safe | Retire environment; managed unused networks removed, user networks preserved |
| Overlapping subnet is rejected | Configure a pool overlapping a host route and verify clear failure |

## 15. Risks and open decisions

| Risk / decision | Mitigation or next step |
|---|---|
| Per-environment ingress means Traefik joins multiple networks | Benchmark at expected application/environment scale |
| Existing Nginx/Traefik uses port 80/443 | Return `PORT_CONFLICT`; never stop it automatically |
| Traefik security update requires Agent release | Pin digest in Agent and maintain a rapid Agent release path |
| Phase 1 containers use default bridge | Migrate on the next deployment and log the network transition |
| Docker subnet pool overlaps provider/host routes | Detect and fail before network creation |
| Host firewall backend differs by distro | Discovery only in N0; define supported backends in N1 |
| Server is behind NAT | Explain direct-ingress limitation; tunnel is a future capability |
| Network ownership is ambiguous | Require managed labels and ownership validation before mutation |

## 16. Related documents

- `spec.md` — product-level requirements.
- `agent-install.md` — installation and firewall guidance.
