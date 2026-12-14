-- Previous releases stored a dormant automatic flag while a group was hidden.
-- Only an explicit new opt-in may start billing for these schedules.
UPDATE group_evaluation_configs
SET automatic = FALSE, revision = revision + 1, updated_at = NOW()
WHERE automatic AND next_run_at IS NULL;

UPDATE group_evaluation_configs e
SET enabled = FALSE, automatic = FALSE, next_run_at = NULL,
    revision = revision + 1, updated_at = NOW()
FROM groups g
WHERE g.id = e.group_id AND g.platform <> 'openai'
  AND (e.enabled OR e.automatic OR e.next_run_at IS NOT NULL);

-- Switching back must not republish old results or restart paid checks.
CREATE OR REPLACE FUNCTION group_evaluation_stop_on_platform_change() RETURNS trigger AS $$
BEGIN
    UPDATE group_evaluation_configs
    SET enabled = FALSE, automatic = FALSE, next_run_at = NULL,
        revision = revision + 1, updated_at = NOW()
    WHERE group_id = NEW.id;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
DROP TRIGGER IF EXISTS group_evaluation_platform_change ON groups;
CREATE TRIGGER group_evaluation_platform_change AFTER UPDATE OF platform ON groups
FOR EACH ROW WHEN (OLD.platform IS DISTINCT FROM NEW.platform)
EXECUTE FUNCTION group_evaluation_stop_on_platform_change();

DROP INDEX IF EXISTS group_evaluation_due;
CREATE INDEX group_evaluation_due ON group_evaluation_configs(next_run_at, group_id) WHERE automatic;
