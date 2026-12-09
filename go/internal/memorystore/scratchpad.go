package memorystore

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const scratchpadSchemaSQL = `
CREATE TABLE IF NOT EXISTS core_memory_scratchpad (
    key          TEXT PRIMARY KEY,
    value        TEXT NOT NULL,
    updated_at   TEXT NOT NULL DEFAULT (datetime('now'))
);
`

// InitScratchpad initializes the scratchpad table schema in the database.
func InitScratchpad(db *sql.DB) error {
	_, err := db.Exec(scratchpadSchemaSQL)
	if err != nil {
		return fmt.Errorf("init scratchpad schema: %w", err)
	}

	// Insert default keys if not present
	_, _ = db.Exec(`INSERT OR IGNORE INTO core_memory_scratchpad (key, value) VALUES ('persona', 'You are a helpful coding assistant.')`)
	_, _ = db.Exec(`INSERT OR IGNORE INTO core_memory_scratchpad (key, value) VALUES ('human', 'No user profile information configured yet.')`)

	return nil
}

// GetScratchpadValue retrieves a core memory value by its key.
func (vs *VectorStore) GetScratchpadValue(ctx context.Context, key string) (string, error) {
	var val string
	err := vs.db.QueryRowContext(ctx, `SELECT value FROM core_memory_scratchpad WHERE key = ?`, key).Scan(&val)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return val, nil
}

// SetScratchpadValue sets or overwrites a core memory value by key.
// Writes retry transient SQLITE_BUSY lock contention (see execBusyRetry).
func (vs *VectorStore) SetScratchpadValue(ctx context.Context, key, value string) error {
	return execBusyRetry(ctx, func(c context.Context) error {
		_, err := vs.db.ExecContext(c, `
			INSERT INTO core_memory_scratchpad (key, value, updated_at)
			VALUES (?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET
				value = excluded.value,
				updated_at = excluded.updated_at
		`, key, value, time.Now().UTC().Format("2006-01-02 15:04:05"))
		return err
	})
}

// AppendScratchpadValue appends text to an existing core memory value.
func (vs *VectorStore) AppendScratchpadValue(ctx context.Context, key, contentToAppend string) error {
	current, err := vs.GetScratchpadValue(ctx, key)
	if err != nil {
		return err
	}
	newValue := current
	if newValue != "" {
		newValue += "\n"
	}
	newValue += contentToAppend

	return vs.SetScratchpadValue(ctx, key, newValue)
}

// GetScratchpadMap returns all keys and values in the core memory scratchpad.
func (vs *VectorStore) GetScratchpadMap(ctx context.Context) (map[string]string, error) {
	rows, err := vs.db.QueryContext(ctx, `SELECT key, value FROM core_memory_scratchpad`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		res[k] = v
	}
	return res, nil
}

// GetScratchpadPrefix returns all scratchpad entries whose key starts with prefix,
// leveraging the PRIMARY KEY B-tree range scan instead of loading the entire table.
func (vs *VectorStore) GetScratchpadPrefix(ctx context.Context, prefix string) (map[string]string, error) {
	if prefix == "" {
		return vs.GetScratchpadMap(ctx)
	}
	upper := prefix[:len(prefix)-1] + string(prefix[len(prefix)-1]+1)
	rows, err := vs.db.QueryContext(ctx, `
		SELECT key, value FROM core_memory_scratchpad
		WHERE key >= ? AND key < ?
		ORDER BY key ASC
	`, prefix, upper)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		res[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return res, nil
}

// DeleteScratchpadKey removes a single key from the core memory scratchpad.
func (vs *VectorStore) DeleteScratchpadKey(ctx context.Context, key string) error {
	return execBusyRetry(ctx, func(c context.Context) error {
		_, err := vs.db.ExecContext(c, `DELETE FROM core_memory_scratchpad WHERE key = ?`, key)
		return err
	})
}

