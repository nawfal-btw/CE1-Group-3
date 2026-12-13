ALTER TABLE public.resources
    ADD COLUMN tailscale_node_id text,
    ADD CONSTRAINT resources_tailscale_node_id_nonblank
        CHECK (tailscale_node_id IS NULL OR tailscale_node_id ~ '[^[:space:]]'),
    ADD CONSTRAINT resources_tailscale_node_id_unique UNIQUE (tailscale_node_id);

ALTER TABLE auth.sessions
    ADD COLUMN claimed_resource_id uuid,
    ADD CONSTRAINT sessions_claimed_resource_fk
        FOREIGN KEY (claimed_resource_id)
        REFERENCES public.resources(id) ON DELETE SET NULL;

CREATE INDEX sessions_claimed_resource_id_idx
    ON auth.sessions (claimed_resource_id)
    WHERE claimed_resource_id IS NOT NULL;
