-- name: CreateQuestNote :one
INSERT INTO quest_notes (quest_id, content)
VALUES (sqlc.arg(quest_id), sqlc.arg(content))
RETURNING id, quest_id, content, created_at, updated_at;

-- name: ListQuestNotes :many
SELECT id, quest_id, content, created_at, updated_at
FROM quest_notes
WHERE quest_id = sqlc.arg(quest_id)
ORDER BY created_at DESC;

-- name: DeleteQuestNote :exec
DELETE FROM quest_notes
WHERE id = sqlc.arg(id) AND quest_id = sqlc.arg(quest_id);

-- name: CreateQuestHistoryEntry :one
INSERT INTO quest_history (quest_id, snapshot)
VALUES (sqlc.arg(quest_id), sqlc.arg(snapshot))
RETURNING id, quest_id, snapshot, created_at;

-- name: ListQuestHistory :many
SELECT id, quest_id, snapshot, created_at
FROM quest_history
WHERE quest_id = sqlc.arg(quest_id)
ORDER BY created_at DESC;

-- name: ListCampaignQuestNotes :many
SELECT n.quest_id, n.content, n.created_at
FROM quest_notes n JOIN quests q ON q.id = n.quest_id
WHERE q.campaign_id = sqlc.arg(campaign_id)
ORDER BY n.created_at DESC, n.id;

-- name: ListCampaignQuestHistory :many
SELECT h.quest_id, h.snapshot, h.created_at
FROM quest_history h JOIN quests q ON q.id = h.quest_id
WHERE q.campaign_id = sqlc.arg(campaign_id)
ORDER BY h.created_at DESC, h.id;
