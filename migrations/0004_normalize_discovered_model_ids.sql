DELETE FROM connection_models AS prefixed
USING provider_connections AS connection, connection_models AS normalized
WHERE prefixed.connection_id = connection.id
  AND normalized.connection_id = prefixed.connection_id
  AND prefixed.upstream_model_id = connection.provider || '/' || normalized.upstream_model_id
  AND normalized.upstream_model_id <> prefixed.upstream_model_id;

UPDATE connection_models AS model
SET upstream_model_id = substr(
    model.upstream_model_id,
    length(connection.provider) + 2
)
FROM provider_connections AS connection
WHERE model.connection_id = connection.id
  AND model.upstream_model_id LIKE connection.provider || '/%';

UPDATE access_keys
SET allowed_models = (
    SELECT coalesce(jsonb_agg(DISTINCT model_id ORDER BY model_id), '[]'::jsonb)
    FROM (
        SELECT CASE
            WHEN entry LIKE 'openai/openai/%'
                THEN substr(entry, length('openai/') + 1)
            WHEN entry LIKE 'deepseek/deepseek/%'
                THEN substr(entry, length('deepseek/') + 1)
            ELSE entry
        END AS model_id
        FROM jsonb_array_elements_text(allowed_models) AS entry
    ) AS normalized
)
WHERE allowed_models::text LIKE '%"openai/openai/%'
   OR allowed_models::text LIKE '%"deepseek/deepseek/%';
