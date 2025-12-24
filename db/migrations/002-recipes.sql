-- Recipes table
CREATE TABLE IF NOT EXISTS recipes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    description TEXT,
    servings TEXT,
    prep_time TEXT,
    cook_time TEXT,
    ingredients_json TEXT NOT NULL,  -- JSON array of {amount, unit, item, notes}
    instructions_json TEXT NOT NULL, -- JSON array of instruction steps
    tags_json TEXT,                   -- JSON array of tags
    source_text TEXT,                 -- Original natural language input
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Record execution of this migration
INSERT OR IGNORE INTO migrations (migration_number, migration_name)
VALUES (002, '002-recipes');
