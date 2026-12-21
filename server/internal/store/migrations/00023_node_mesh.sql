-- +goose Up
-- The WireGuard mesh between nodes. Each node's agent makes its own key pair and reports the
-- public key; the master gives the node an address in 10.88.0.0/16 and tells every node about the
-- others, so Traefik on one node can reach the containers of another node over an encrypted link.
CREATE TABLE IF NOT EXISTS node_mesh (
    node_id TEXT PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
    public_key TEXT NOT NULL,
    listen_port INTEGER NOT NULL,
    mesh_ip TEXT NOT NULL UNIQUE,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Which nodes of a service have gone live with a release at least once, so other nodes only send
-- traffic to a node that has a container to answer it.
CREATE TABLE IF NOT EXISTS service_node_releases (
    service_id TEXT NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    deployment_id TEXT NOT NULL DEFAULT '',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (service_id, node_id)
);

-- +goose Down
DROP TABLE IF EXISTS service_node_releases;
DROP TABLE IF EXISTS node_mesh;
