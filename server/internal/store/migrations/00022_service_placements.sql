-- +goose Up
-- Extra nodes a service also runs on. services.node_id stays the primary node (cron jobs, exec,
-- volume backups); every node listed here gets the same release, built or pulled on that node, and
-- routes for the same domains, so traffic can be spread across them.
CREATE TABLE IF NOT EXISTS service_placements (
    service_id TEXT NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    node_id TEXT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (service_id, node_id)
);
CREATE INDEX IF NOT EXISTS idx_service_placements_node_id ON service_placements(node_id);

-- +goose Down
DROP TABLE IF EXISTS service_placements;
