-- name: CreateRecipe :one
INSERT INTO recipes (title, description, servings, prep_time, cook_time, ingredients_json, instructions_json, tags_json, source_text, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetRecipe :one
SELECT * FROM recipes WHERE id = ?;

-- name: ListRecipes :many
SELECT id, title, description, servings, prep_time, cook_time, tags_json, created_at, updated_at
FROM recipes
ORDER BY updated_at DESC;

-- name: UpdateRecipe :one
UPDATE recipes
SET title = ?, description = ?, servings = ?, prep_time = ?, cook_time = ?,
    ingredients_json = ?, instructions_json = ?, tags_json = ?, updated_at = ?
WHERE id = ?
RETURNING *;

-- name: DeleteRecipe :exec
DELETE FROM recipes WHERE id = ?;

-- name: SearchRecipes :many
SELECT id, title, description, servings, prep_time, cook_time, tags_json, created_at, updated_at
FROM recipes
WHERE title LIKE ? OR description LIKE ? OR tags_json LIKE ?
ORDER BY updated_at DESC;
