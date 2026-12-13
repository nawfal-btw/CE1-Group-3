DROP INDEX auth.sessions_claimed_resource_id_idx;
ALTER TABLE auth.sessions DROP COLUMN claimed_resource_id;
ALTER TABLE public.resources DROP COLUMN tailscale_node_id;
