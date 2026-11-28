# Traefik

Traefik configuration:

- Control Plane: TLS termination for the dashboard and API, and TLS passthrough (SNI-based TCP routing) for the Agent endpoint (spec 7.1).
- Managed VPS: static configuration for the file provider. The Agent writes the dynamic configuration; Traefik never mounts the Docker socket (spec 10).
