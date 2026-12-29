-- +goose Up
-- A fixed, empty search path means the trigger can never be led to someone else's function.
ALTER FUNCTION set_updated_at() SET search_path = '';

-- +goose Down
ALTER FUNCTION set_updated_at() RESET search_path;
