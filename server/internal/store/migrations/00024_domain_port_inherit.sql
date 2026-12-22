-- +goose Up
-- Port 0 means the domain uses the service's port. Port 80 used to be filled in when none was
-- given, so it is cleared where the service itself does not list 80. Compose routes keep theirs.
UPDATE service_domains SET port = 0
WHERE port = 80 AND service_id IN (
    SELECT s.id FROM services s
    WHERE TRIM(s.compose_file) = '' AND s.type != 'compose'
      AND NOT EXISTS (
          SELECT 1 FROM json_each(CASE WHEN json_valid(s.ports) THEN s.ports ELSE '[]' END) WHERE value = 80
      )
);

-- +goose Down
UPDATE service_domains SET port = 80 WHERE port = 0;
