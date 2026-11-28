-- +goose Up
-- user_llm_providers holds the model provider an account brings itself: an
-- API key or, later, a connected ChatGPT account. secret is AES-256-GCM
-- ciphertext (nonce first) under the server key named by key_id, bound to the
-- user and provider. key_hint is the last four characters of an API key, the
-- only part any API returns.
CREATE TABLE user_llm_providers (
  user_id    uuid        PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  provider   text        NOT NULL CHECK (provider IN ('claude', 'openrouter', 'openai', 'chatgpt')),
  model      text        NOT NULL DEFAULT '',
  key_id     text        NOT NULL,
  secret     bytea       NOT NULL,
  key_hint   text        NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE user_llm_providers;
