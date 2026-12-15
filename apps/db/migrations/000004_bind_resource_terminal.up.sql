ALTER TABLE resources
    ADD COLUMN tailscale_node_id text,
    ADD CONSTRAINT resources_tailscale_node_id_nonblank
        CHECK (tailscale_node_id IS NULL OR tailscale_node_id ~ '[^[:space:]]'),
    ADD CONSTRAINT resources_tailscale_node_id_unique UNIQUE (tailscale_node_id);
