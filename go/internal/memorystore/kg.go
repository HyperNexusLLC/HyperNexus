// Knowledge graph persistence — the entities/relations layer of the
// memory-first pivot (TODO (c)): schema + commit path behind the
// /api/knowledge/* surfaces.
//
// Identity philosophy mirrors the vault's deriveMemID contract: NO
// time-minted ids anywhere. Entities key on (name, type), observations on
// (entity, content), relations on (from, to, type) — every write is
// INSERT OR IGNORE, so re-committing a graph is a no-op and two machines
// that saw the same knowledge converge row-for-row.
//
// Everything that lands here passes controlplane.RedactForIngest first (the
// derive-over-redacted invariant's ingest tier): a credential shape must
// never persist, even inside an observation.
package memorystore

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/controlplane"
)

// KGEntity is a node: a named thing of a type ("person", "project", ...).
type KGEntity struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// KGObservation attaches prose to an entity (factual notes, evidence).
type KGObservation struct {
	Entity  string `json:"entity"` // entity NAME; resolved to its row at commit
	Type    string `json:"type"`   // optional entity type for resolution
	Content string `json:"content"`
}

// KGRelation is a directed, typed edge between two entities by name.
type KGRelation struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// KGNode / KGEdge are the read shapes for /api/knowledge/graph. Node ID is
// the row id as a string (names are only unique per type); Label is the name.
type KGNode struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Type         string   `json:"type"`
	Observations []string `json:"observations,omitempty"`
}

type KGEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// KGStore persists the graph into the same SQLite as the vault (co-located
// storage: one file, one backup story, one at-rest policy).
type KGStore struct {
	db *sql.DB
}

// OpenKGStore creates the schema if needed and returns a ready store.
func OpenKGStore(db *sql.DB) (*KGStore, error) {
	if db == nil {
		return nil, errors.New("kg: nil db")
	}
	k := &KGStore{db: db}
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS kg_entities (
			id INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			entity_type TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
			UNIQUE(name, entity_type)
		)`,
		`CREATE TABLE IF NOT EXISTS kg_observations (
			id INTEGER PRIMARY KEY,
			entity_id INTEGER NOT NULL REFERENCES kg_entities(id),
			content TEXT NOT NULL,
			created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
			UNIQUE(entity_id, content)
		)`,
		`CREATE TABLE IF NOT EXISTS kg_relations (
			from_id INTEGER NOT NULL REFERENCES kg_entities(id),
			to_id INTEGER NOT NULL REFERENCES kg_entities(id),
			relation TEXT NOT NULL,
			created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
			UNIQUE(from_id, to_id, relation)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_kg_observations_entity ON kg_observations(entity_id)`,
		`CREATE INDEX IF NOT EXISTS idx_kg_relations_from ON kg_relations(from_id)`,
		`CREATE INDEX IF NOT EXISTS idx_kg_relations_to ON kg_relations(to_id)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			return nil, fmt.Errorf("kg schema: %w", err)
		}
	}
	return k, nil
}

// resolveEntity resolves (or creates) an entity row, returning whether it
// inserted. Names and types pass the ingest redaction gate first — the
// identity key is the REDACTED name. Type-aware resolution: an explicit type
// keys on (name, type); an EMPTY type binds to any existing entity with that
// name (lowest id for determinism) so name-only references — observations
// and relations carry no type — attach to the existing node instead of
// forking a same-name shadow row. (Learned the hard way: shadow rows made a
// 2-entity graph report 4 and seeded query matches twice.)
func (k *KGStore) resolveEntity(name, entityType string) (int64, bool, error) {
	name, _ = controlplane.RedactForIngest(strings.TrimSpace(name))
	entityType, _ = controlplane.RedactForIngest(strings.TrimSpace(entityType))
	if name == "" {
		return 0, false, errors.New("kg: entity name required")
	}
	if entityType == "" {
		var id int64
		err := k.db.QueryRow(`SELECT id FROM kg_entities WHERE name = ? ORDER BY id LIMIT 1`, name).Scan(&id)
		if err == nil {
			return id, false, nil
		}
		if err != sql.ErrNoRows {
			return 0, false, err
		}
		res, err := k.db.Exec(`INSERT OR IGNORE INTO kg_entities(name, entity_type) VALUES(?, '')`, name)
		if err != nil {
			return 0, false, err
		}
		n, _ := res.RowsAffected()
		err = k.db.QueryRow(`SELECT id FROM kg_entities WHERE name = ? ORDER BY id LIMIT 1`, name).Scan(&id)
		return id, n > 0, err
	}
	res, err := k.db.Exec(`INSERT OR IGNORE INTO kg_entities(name, entity_type) VALUES(?, ?)`, name, entityType)
	if err != nil {
		return 0, false, err
	}
	n, _ := res.RowsAffected()
	var id int64
	err = k.db.QueryRow(`SELECT id FROM kg_entities WHERE name = ? AND entity_type = ?`, name, entityType).Scan(&id)
	return id, n > 0, err
}

// AddEntities commits entities idempotently. Returns rows actually added.
func (k *KGStore) AddEntities(ents []KGEntity) (int64, error) {
	var added int64
	for _, e := range ents {
		_, inserted, err := k.resolveEntity(e.Name, e.Type)
		if err != nil {
			return added, err
		}
		if inserted {
			added++
		}
	}
	return added, nil
}

// AddObservations commits observations idempotently, creating the target
// entity when missing. Returns rows actually added.
func (k *KGStore) AddObservations(obs []KGObservation) (int64, error) {
	var added int64
	for _, o := range obs {
		entityID, _, err := k.resolveEntity(o.Entity, o.Type)
		if err != nil {
			return added, err
		}
		content, _ := controlplane.RedactForIngest(strings.TrimSpace(o.Content))
		if content == "" {
			continue
		}
		res, err := k.db.Exec(`INSERT OR IGNORE INTO kg_observations(entity_id, content) VALUES(?, ?)`, entityID, content)
		if err != nil {
			return added, err
		}
		if n, err := res.RowsAffected(); err == nil {
			added += n
		}
	}
	return added, nil
}

// AddRelations commits edges idempotently, creating endpoint entities when
// missing. Returns rows actually added.
func (k *KGStore) AddRelations(rels []KGRelation) (int64, error) {
	var added int64
	for _, r := range rels {
		fromID, _, err := k.resolveEntity(r.From, "")
		if err != nil {
			return added, err
		}
		toID, _, err := k.resolveEntity(r.To, "")
		if err != nil {
			return added, err
		}
		relation, _ := controlplane.RedactForIngest(strings.TrimSpace(r.Type))
		if relation == "" {
			continue
		}
		res, err := k.db.Exec(`INSERT OR IGNORE INTO kg_relations(from_id, to_id, relation) VALUES(?, ?, ?)`, fromID, toID, relation)
		if err != nil {
			return added, err
		}
		if n, err := res.RowsAffected(); err == nil {
			added += n
		}
	}
	return added, nil
}

// Graph reads the reachable subgraph. query matches name/type/observation
// content ("" = everything); depth expands over relations (0 or 1 = seeds
// only). BFS runs in Go over one relations fetch — simpler and bounded,
// which fits the graph's expected scale (see the caps).
func (k *KGStore) Graph(query string, depth int) ([]KGNode, []KGEdge, error) {
	if depth < 0 {
		depth = 0
	}
	const maxNodes, maxObs = 500, 20

	// Seed set.
	var rows *sql.Rows
	var err error
	q := strings.TrimSpace(query)
	if q == "" {
		rows, err = k.db.Query(`SELECT id, name, entity_type FROM kg_entities ORDER BY id LIMIT ?`, maxNodes)
	} else {
		like := "%" + q + "%"
		rows, err = k.db.Query(`SELECT DISTINCT e.id, e.name, e.entity_type FROM kg_entities e
			LEFT JOIN kg_observations o ON o.entity_id = e.id
			WHERE e.name LIKE ? OR e.entity_type LIKE ? OR o.content LIKE ?
			ORDER BY e.id LIMIT ?`, like, like, like, maxNodes)
	}
	if err != nil {
		return nil, nil, err
	}
	seed := map[int64]KGNode{}
	for rows.Next() {
		var id int64
		var n KGNode
		var label, typ string
		if err := rows.Scan(&id, &label, &typ); err != nil {
			continue
		}
		n = KGNode{ID: fmt.Sprintf("%d", id), Label: label, Type: typ}
		seed[id] = n
	}
	rows.Close()

	// Relations fetch (bounded) + BFS expansion to `depth`.
	rr, err := k.db.Query(`SELECT from_id, to_id, relation FROM kg_relations LIMIT 5000`)
	if err != nil {
		return nil, nil, err
	}
	type rel struct{ from, to int64; typ string }
	var all []rel
	for rr.Next() {
		var r rel
		if err := rr.Scan(&r.from, &r.to, &r.typ); err == nil {
			all = append(all, r)
		}
	}
	rr.Close()

	reachable := map[int64]bool{}
	for id := range seed {
		reachable[id] = true
	}
	frontier := reachable
	for d := 0; d < depth; d++ {
		next := map[int64]bool{}
		for _, r := range all {
			if frontier[r.from] && !reachable[r.to] {
				next[r.to] = true
			}
			if frontier[r.to] && !reachable[r.from] {
				next[r.from] = true
			}
		}
		if len(next) == 0 {
			break
		}
		for id := range next {
			reachable[id] = true
		}
		frontier = next
		if len(reachable) >= maxNodes {
			break
		}
	}

	// Fetch discovered (non-seed) node labels.
	nodes := make([]KGNode, 0, len(reachable))
	for id := range seed {
		nodes = append(nodes, seed[id])
	}
	for id := range reachable {
		if _, ok := seed[id]; ok {
			continue
		}
		var label, typ string
		if err := k.db.QueryRow(`SELECT name, entity_type FROM kg_entities WHERE id = ?`, id).Scan(&label, &typ); err != nil {
			continue
		}
		nodes = append(nodes, KGNode{ID: fmt.Sprintf("%d", id), Label: label, Type: typ})
	}

	// Observations per node (capped).
	for i := range nodes {
		or, err := k.db.Query(`SELECT content FROM kg_observations WHERE entity_id = ? ORDER BY id LIMIT ?`, nodes[i].ID, maxObs)
		if err != nil {
			continue
		}
		for or.Next() {
			var c string
			if or.Scan(&c) == nil {
				nodes[i].Observations = append(nodes[i].Observations, c)
			}
		}
		or.Close()
	}

	// Edges within the reachable set.
	edges := make([]KGEdge, 0, len(all))
	for _, r := range all {
		if reachable[r.from] && reachable[r.to] {
			edges = append(edges, KGEdge{
				From: fmt.Sprintf("%d", r.from),
				To:   fmt.Sprintf("%d", r.to),
				Type: r.typ,
			})
		}
	}
	return nodes, edges, nil
}

// Stats counts the graph (for /api/knowledge/stats enrichment).
func (k *KGStore) Stats() (entities, relations, observations int64, err error) {
	if err = k.db.QueryRow(`SELECT COUNT(*) FROM kg_entities`).Scan(&entities); err != nil {
		return
	}
	if err = k.db.QueryRow(`SELECT COUNT(*) FROM kg_relations`).Scan(&relations); err != nil {
		return
	}
	err = k.db.QueryRow(`SELECT COUNT(*) FROM kg_observations`).Scan(&observations)
	return
}
