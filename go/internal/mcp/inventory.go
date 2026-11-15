package mcp

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "github.com/glebarez/go-sqlite"

	"gitlab.com/HyperNexusLLC/HyperNexus/internal/database"
)

type ServerEntry struct {
	UUID               string            `json:"uuid"`
	Name               string            `json:"name"`
	DisplayName        string            `json:"displayName"`
	Type               string            `json:"type"`
	Command            string            `json:"command"`
	Args               []string          `json:"args"`
	Env                map[string]string `json:"env"`
	URL                string            `json:"url"`
	Description        string            `json:"description"`
	Enabled            bool              `json:"enabled"`
	AlwaysOn           bool              `json:"alwaysOn"`
	Tags               []string          `json:"tags"`
	AlwaysOnAdvertised bool              `json:"alwaysOnAdvertised"`
}

type ToolEntry struct {
	Name               string      `json:"name"`
	Description        string      `json:"description"`
	Server             string      `json:"server"`
	ServerDisplayName  string      `json:"serverDisplayName"`
	ServerTags         []string    `json:"serverTags"`
	ToolTags           []string    `json:"toolTags"`
	SemanticGroup      string      `json:"semanticGroup"`
	SemanticGroupLabel string      `json:"semanticGroupLabel"`
	AdvertisedName     string      `json:"advertisedName"`
	Keywords           []string    `json:"keywords"`
	AlwaysOn           bool        `json:"alwaysOn"`
	OriginalName       string      `json:"originalName"`
	InputSchema        interface{} `json:"inputSchema"`
}

type Inventory struct {
	Servers  []ServerEntry `json:"servers"`
	Tools    []ToolEntry   `json:"tools"`
	Source   string        `json:"source"`
	CachedAt string        `json:"cachedAt,omitempty"`
}

type RuntimeOverlayServer struct {
	Name                string            `json:"name"`
	Command             string            `json:"command,omitempty"`
	Args                []string          `json:"args,omitempty"`
	Env                 map[string]string `json:"env,omitempty"`
	RuntimeConnected    bool              `json:"runtimeConnected"`
	ToolCount           int               `json:"toolCount"`
	ToolInventoryStatus string            `json:"toolInventoryStatus"`
	IntegrationLevel    string            `json:"integrationLevel"`
	Source              string            `json:"source"`
	Tools               []MetadataTool    `json:"tools,omitempty"`
	LastCheckedAt       string            `json:"lastCheckedAt,omitempty"`
	LastError           string            `json:"lastError,omitempty"`
}

type InventoryCacheSnapshot struct {
	Version        int                    `json:"version"`
	CachedAt       string                 `json:"cachedAt"`
	Inventory      Inventory              `json:"inventory"`
	RuntimeOverlay []RuntimeOverlayServer `json:"runtimeOverlay,omitempty"`
}

type inventoryFileSig struct {
	exists bool
	size   int64
	mtime  int64
}

type inventorySourceKey struct {
	workspaceRoot string
	mainConfigDir string
	cachePath     string
	mcpJSONC      inventoryFileSig
	mcpJSON       inventoryFileSig
	dbFile        inventoryFileSig
	dbWAL         inventoryFileSig
	cacheFile     inventoryFileSig
}

type cachedSnapshotEntry struct {
	sig      inventoryFileSig
	snapshot InventoryCacheSnapshot
}

var (
	inventoryRAMMu   sync.RWMutex
	liveInvRAMCache  = map[string]struct {
		key inventorySourceKey
		inv Inventory
	}{}
	snapshotRAMCache = map[string]cachedSnapshotEntry{}
)

func statFileSig(path string) inventoryFileSig {
	if strings.TrimSpace(path) == "" {
		return inventoryFileSig{}
	}
	st, err := os.Stat(path)
	if err != nil {
		return inventoryFileSig{}
	}
	return inventoryFileSig{
		exists: true,
		size:   st.Size(),
		mtime:  st.ModTime().UnixNano(),
	}
}

func buildInventorySourceKey(workspaceRoot, mainConfigDir, cachePath string) inventorySourceKey {
	return inventorySourceKey{
		workspaceRoot: workspaceRoot,
		mainConfigDir: mainConfigDir,
		cachePath:     cachePath,
		mcpJSONC:      statFileSig(filepath.Join(mainConfigDir, "mcp.jsonc")),
		mcpJSON:       statFileSig(filepath.Join(mainConfigDir, "mcp.json")),
		dbFile:        statFileSig(filepath.Join(workspaceRoot, "hypernexus.db")),
		dbWAL:         statFileSig(filepath.Join(workspaceRoot, "hypernexus.db-wal")),
		cacheFile:     statFileSig(cachePath),
	}
}

func cloneSnapshotValue(src InventoryCacheSnapshot) *InventoryCacheSnapshot {
	return &InventoryCacheSnapshot{
		Version:        src.Version,
		CachedAt:       src.CachedAt,
		Inventory:      cloneInventoryValue(src.Inventory),
		RuntimeOverlay: cloneRuntimeOverlayServers(src.RuntimeOverlay),
	}
}

func LoadInventory(workspaceRoot, mainConfigDir string) (*Inventory, error) {
	return LoadInventoryWithCache(workspaceRoot, mainConfigDir, "")
}

func LoadInventoryWithCache(workspaceRoot, mainConfigDir, cachePath string) (*Inventory, error) {
	mapKey := workspaceRoot + "\x00" + mainConfigDir + "\x00" + cachePath
	srcKey := buildInventorySourceKey(workspaceRoot, mainConfigDir, cachePath)

	inventoryRAMMu.RLock()
	if hit, ok := liveInvRAMCache[mapKey]; ok && hit.key == srcKey {
		cloned := cloneInventoryValue(hit.inv)
		inventoryRAMMu.RUnlock()
		return &cloned, nil
	}
	inventoryRAMMu.RUnlock()

	liveInventory, err := loadLiveInventory(workspaceRoot, mainConfigDir)
	if err != nil {
		return nil, err
	}
	var resolved *Inventory
	if hasInventoryContents(liveInventory) {
		if cachePath != "" {
			persistedAt := time.Now().UTC().Format(time.RFC3339)
			liveInventory.CachedAt = persistedAt
			_ = saveInventoryCache(cachePath, liveInventory, persistedAt)
		}
		resolved = liveInventory
	} else if cachePath != "" {
		if cached, cacheErr := loadInventoryCache(cachePath); cacheErr == nil && cached != nil {
			resolved = cached
		}
	}
	if resolved == nil {
		resolved = liveInventory
	}

	postKey := buildInventorySourceKey(workspaceRoot, mainConfigDir, cachePath)
	inventoryRAMMu.Lock()
	liveInvRAMCache[mapKey] = struct {
		key inventorySourceKey
		inv Inventory
	}{
		key: postKey,
		inv: cloneInventoryValue(*resolved),
	}
	inventoryRAMMu.Unlock()

	return resolved, nil
}

func SyncInventoryCacheFromLiveSources(workspaceRoot, mainConfigDir, cachePath string) (*Inventory, error) {
	liveInventory, err := loadLiveInventory(workspaceRoot, mainConfigDir)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cachePath) == "" {
		return liveInventory, nil
	}
	var preservedOverlay []RuntimeOverlayServer
	if snapshot, err := LoadInventoryCacheSnapshot(cachePath); err == nil && snapshot != nil {
		preservedOverlay = cloneRuntimeOverlayServers(snapshot.RuntimeOverlay)
	}
	if hasInventoryContents(liveInventory) {
		persistedAt := time.Now().UTC().Format(time.RFC3339)
		liveInventory.CachedAt = persistedAt
		if err := writeInventoryCacheSnapshot(cachePath, &InventoryCacheSnapshot{
			Version:        1,
			CachedAt:       persistedAt,
			Inventory:      cloneInventoryValue(*liveInventory),
			RuntimeOverlay: preservedOverlay,
		}); err != nil {
			return nil, err
		}
		return liveInventory, nil
	}
	if hasRuntimeOverlayContents(preservedOverlay) {
		persistedAt := time.Now().UTC().Format(time.RFC3339)
		if err := writeInventoryCacheSnapshot(cachePath, &InventoryCacheSnapshot{
			Version:        1,
			CachedAt:       persistedAt,
			Inventory:      Inventory{Servers: []ServerEntry{}, Tools: []ToolEntry{}, Source: "empty", CachedAt: persistedAt},
			RuntimeOverlay: preservedOverlay,
		}); err != nil {
			return nil, err
		}
		liveInventory.CachedAt = persistedAt
		return liveInventory, nil
	}
	if err := removeInventoryCache(cachePath); err != nil {
		return nil, err
	}
	return liveInventory, nil
}

func SyncRuntimeOverlayCache(cachePath string, overlay []RuntimeOverlayServer) error {
	if strings.TrimSpace(cachePath) == "" {
		return nil
	}
	var snapshot *InventoryCacheSnapshot
	var err error
	snapshot, err = LoadInventoryCacheSnapshot(cachePath)
	if err != nil {
		snapshot = &InventoryCacheSnapshot{
			Version:   1,
			CachedAt:  time.Now().UTC().Format(time.RFC3339),
			Inventory: Inventory{Servers: []ServerEntry{}, Tools: []ToolEntry{}, Source: "empty"},
		}
	}
	snapshot.Version = 1
	snapshot.RuntimeOverlay = cloneRuntimeOverlayServers(overlay)
	if snapshot.Inventory.CachedAt == "" {
		snapshot.Inventory.CachedAt = snapshot.CachedAt
	}
	if hasInventoryContents(&snapshot.Inventory) || hasRuntimeOverlayContents(snapshot.RuntimeOverlay) {
		snapshot.CachedAt = time.Now().UTC().Format(time.RFC3339)
		if snapshot.Inventory.CachedAt == "" {
			snapshot.Inventory.CachedAt = snapshot.CachedAt
		}
		return writeInventoryCacheSnapshot(cachePath, snapshot)
	}
	return removeInventoryCache(cachePath)
}

func LoadInventoryCacheSnapshot(cachePath string) (*InventoryCacheSnapshot, error) {
	sig := statFileSig(cachePath)
	if sig.exists {
		inventoryRAMMu.RLock()
		if hit, ok := snapshotRAMCache[cachePath]; ok && hit.sig == sig {
			cloned := cloneSnapshotValue(hit.snapshot)
			inventoryRAMMu.RUnlock()
			return cloned, nil
		}
		inventoryRAMMu.RUnlock()
	}

	data, err := os.ReadFile(cachePath)
	if err != nil {
		return nil, err
	}
	var snapshot InventoryCacheSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	if snapshot.Version == 0 {
		snapshot.Version = 1
	}
	sortInventory(&snapshot.Inventory)

	if postSig := statFileSig(cachePath); postSig.exists {
		inventoryRAMMu.Lock()
		snapshotRAMCache[cachePath] = cachedSnapshotEntry{
			sig:      postSig,
			snapshot: *cloneSnapshotValue(snapshot),
		}
		inventoryRAMMu.Unlock()
	}
	return &snapshot, nil
}

func loadLiveInventory(workspaceRoot, mainConfigDir string) (*Inventory, error) {
	inventory := &Inventory{
		Servers: []ServerEntry{},
		Tools:   []ToolEntry{},
		Source:  "empty",
	}

	configServers, err := loadConfigServers(mainConfigDir)
	if err == nil && len(configServers) > 0 {
		for name, server := range configServers {
			sEntry := ServerEntry{
				UUID:        "config:" + name,
				Name:        name,
				DisplayName: name,
				Type:        "STDIO",
				Enabled:     !server.Disabled,
			}
			if server.URL != "" {
				sEntry.URL = server.URL
				sEntry.Type = "SSE"
			}
			if server.Command != "" {
				sEntry.Command = server.Command
			}
			sEntry.Args = append([]string(nil), server.Args...)
			sEntry.Env = cloneStringMap(server.Env)
			sEntry.Description = server.Description
			inventory.Servers = append(inventory.Servers, sEntry)

			for _, tool := range server.Meta.Tools {
				inventory.Tools = append(inventory.Tools, ToolEntryFromMetadata(name, MetadataTool{
					Name:        tool.Name,
					Description: tool.Description,
					InputSchema: tool.InputSchema,
					AlwaysOn:    tool.AlwaysOn,
				}))
			}
		}
		inventory.Source = "config"
	}

	dbPath := filepath.Join(workspaceRoot, "hypernexus.db")
	var db *sql.DB
	if st, statErr := os.Stat(dbPath); statErr == nil && st.Size() > 0 {
		db, err = database.Open("sqlite", dbPath)
	} else {
		err = os.ErrNotExist
	}
	if err == nil && db != nil {
		db.Exec("PRAGMA journal_mode=WAL")
		db.Exec("PRAGMA busy_timeout=5000")
		defer db.Close()
		dbToolCountBefore := len(inventory.Tools)

		rows, err := db.Query("SELECT uuid, name, type, command, args, env, url, description, enabled, always_on FROM mcp_servers")
		if err == nil {
			for rows.Next() {
				var s ServerEntry
				var argsRaw, envRaw []byte
				var urlOpt, descOpt sql.NullString
				err := rows.Scan(&s.UUID, &s.Name, &s.Type, &s.Command, &argsRaw, &envRaw, &urlOpt, &descOpt, &s.Enabled, &s.AlwaysOn)
				if err == nil {
					_ = json.Unmarshal(argsRaw, &s.Args)
					_ = json.Unmarshal(envRaw, &s.Env)
					s.URL = urlOpt.String
					s.Description = descOpt.String
					s.DisplayName = s.Name
					s.AlwaysOnAdvertised = s.AlwaysOn
					inventory.Servers = append(inventory.Servers, s)
				}
			}
			rows.Close()
		}

		tRows, err := db.Query("SELECT name, description, mcp_server_uuid, always_on, tool_schema FROM tools")
		if err == nil {
			serverMap := make(map[string]string)
			for _, s := range inventory.Servers {
				serverMap[s.UUID] = s.Name
			}

			for tRows.Next() {
				var t ToolEntry
				var serverUUID string
				var schemaRaw []byte
				err := tRows.Scan(&t.OriginalName, &t.Description, &serverUUID, &t.AlwaysOn, &schemaRaw)
				if err == nil {
					serverName := serverMap[serverUUID]
					if serverName == "" {
						serverName = "unknown"
					}
					t.Server = serverName
					t.ServerDisplayName = serverName
					t.Name = serverName + "__" + t.OriginalName
					t.AdvertisedName = t.Name
					_ = json.Unmarshal(schemaRaw, &t.InputSchema)
					inventory.Tools = append(inventory.Tools, t)
				}
			}
			tRows.Close()
		}

		if len(inventory.Tools) > dbToolCountBefore {
			inventory.Source = "database"
		}
	}

	sortInventory(inventory)

	// Warmup: when the tool list is empty but servers exist, generate pseudo-tools
	// from server names and descriptions so mcp.searchTools has something to index.
	if len(inventory.Tools) == 0 && len(inventory.Servers) > 0 {
		for _, s := range inventory.Servers {
			desc := s.Description
			if desc == "" {
				desc = "MCP server " + s.Name
			}
			inventory.Tools = append(inventory.Tools, ToolEntryFromMetadata(s.Name, MetadataTool{
				Name:        s.Name,
				Description: desc,
				InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			}))
		}
		sortInventory(inventory)
	}

	return inventory, nil
}

type configServer struct {
	Command     string            `json:"command"`
	Args        []string          `json:"args"`
	Env         map[string]string `json:"env"`
	URL         string            `json:"url"`
	Description string            `json:"description"`
	Disabled    bool              `json:"disabled"`
	Meta        struct {
		Tools []struct {
			Name        string      `json:"name"`
			Description string      `json:"description"`
			InputSchema interface{} `json:"inputSchema"`
			AlwaysOn    bool        `json:"alwaysOn"`
		} `json:"tools"`
	} `json:"_meta"`
}

type mcpConfig struct {
	McpServers map[string]configServer `json:"mcpServers"`
}

func loadConfigServers(configDir string) (map[string]configServer, error) {
	path := filepath.Join(configDir, "mcp.jsonc")
	data, err := os.ReadFile(path)
	if err != nil {
		path = filepath.Join(configDir, "mcp.json")
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, err
		}
	}

	lines := strings.Split(string(data), "\n")
	var clean []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		clean = append(clean, line)
	}

	var config mcpConfig
	err = json.Unmarshal([]byte(strings.Join(clean, "\n")), &config)
	if err != nil {
		return nil, err
	}

	return config.McpServers, nil
}

func loadInventoryCache(cachePath string) (*Inventory, error) {
	snapshot, err := LoadInventoryCacheSnapshot(cachePath)
	if err != nil {
		return nil, err
	}
	inventory := cloneInventoryValue(snapshot.Inventory)
	inventory.Source = "cache"
	if inventory.CachedAt == "" {
		inventory.CachedAt = snapshot.CachedAt
	}
	sortInventory(&inventory)
	return &inventory, nil
}

func saveInventoryCache(cachePath string, inventory *Inventory, cachedAt string) error {
	if strings.TrimSpace(cachePath) == "" || inventory == nil {
		return nil
	}
	var preservedOverlay []RuntimeOverlayServer
	if snapshot, err := LoadInventoryCacheSnapshot(cachePath); err == nil && snapshot != nil {
		preservedOverlay = cloneRuntimeOverlayServers(snapshot.RuntimeOverlay)
	}
	return writeInventoryCacheSnapshot(cachePath, &InventoryCacheSnapshot{
		Version:        1,
		CachedAt:       cachedAt,
		Inventory:      cloneInventoryValue(*inventory),
		RuntimeOverlay: preservedOverlay,
	})
}

func writeInventoryCacheSnapshot(cachePath string, snapshot *InventoryCacheSnapshot) error {
	if strings.TrimSpace(cachePath) == "" || snapshot == nil {
		return nil
	}
	snapshot.Version = 1
	if snapshot.CachedAt == "" {
		snapshot.CachedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if snapshot.Inventory.CachedAt == "" {
		snapshot.Inventory.CachedAt = snapshot.CachedAt
	}
	snapshot.Inventory = cloneInventoryValue(snapshot.Inventory)
	snapshot.RuntimeOverlay = cloneRuntimeOverlayServers(snapshot.RuntimeOverlay)
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(cachePath, data, 0o644); err != nil {
		return err
	}
	if postSig := statFileSig(cachePath); postSig.exists {
		inventoryRAMMu.Lock()
		snapshotRAMCache[cachePath] = cachedSnapshotEntry{
			sig:      postSig,
			snapshot: *cloneSnapshotValue(*snapshot),
		}
		inventoryRAMMu.Unlock()
	}
	return nil
}

func removeInventoryCache(cachePath string) error {
	if strings.TrimSpace(cachePath) == "" {
		return nil
	}
	err := os.Remove(cachePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	inventoryRAMMu.Lock()
	delete(snapshotRAMCache, cachePath)
	inventoryRAMMu.Unlock()
	return nil
}

func hasInventoryContents(inventory *Inventory) bool {
	if inventory == nil {
		return false
	}
	return len(inventory.Servers) > 0 || len(inventory.Tools) > 0
}

func hasRuntimeOverlayContents(overlay []RuntimeOverlayServer) bool {
	for _, record := range overlay {
		if strings.TrimSpace(record.Name) == "" {
			continue
		}
		if len(record.Tools) == 0 {
			continue
		}
		return true
	}
	return false
}

func sortInventory(inventory *Inventory) {
	if inventory == nil {
		return
	}
	sort.Slice(inventory.Servers, func(i, j int) bool {
		left := inventory.Servers[i]
		right := inventory.Servers[j]
		if left.Name == right.Name {
			return left.UUID < right.UUID
		}
		return left.Name < right.Name
	})
	sort.Slice(inventory.Tools, func(i, j int) bool {
		left := inventory.Tools[i]
		right := inventory.Tools[j]
		leftName := left.AdvertisedName
		if strings.TrimSpace(leftName) == "" {
			leftName = left.Name
		}
		rightName := right.AdvertisedName
		if strings.TrimSpace(rightName) == "" {
			rightName = right.Name
		}
		if leftName == rightName {
			return left.Server < right.Server
		}
		return leftName < rightName
	})
}

func cloneInventoryValue(source Inventory) Inventory {
	return Inventory{
		Servers:  cloneServerEntries(source.Servers),
		Tools:    cloneToolEntries(source.Tools),
		Source:   source.Source,
		CachedAt: source.CachedAt,
	}
}

func cloneServerEntries(source []ServerEntry) []ServerEntry {
	if len(source) == 0 {
		return []ServerEntry{}
	}
	cloned := make([]ServerEntry, 0, len(source))
	for _, entry := range source {
		copyEntry := entry
		copyEntry.Args = append([]string(nil), entry.Args...)
		copyEntry.Env = cloneStringMap(entry.Env)
		copyEntry.Tags = append([]string(nil), entry.Tags...)
		cloned = append(cloned, copyEntry)
	}
	return cloned
}

func cloneToolEntries(source []ToolEntry) []ToolEntry {
	if len(source) == 0 {
		return []ToolEntry{}
	}
	cloned := make([]ToolEntry, 0, len(source))
	for _, entry := range source {
		copyEntry := entry
		copyEntry.ServerTags = append([]string(nil), entry.ServerTags...)
		copyEntry.ToolTags = append([]string(nil), entry.ToolTags...)
		copyEntry.Keywords = append([]string(nil), entry.Keywords...)
		cloned = append(cloned, copyEntry)
	}
	return cloned
}

func cloneRuntimeOverlayServers(source []RuntimeOverlayServer) []RuntimeOverlayServer {
	if len(source) == 0 {
		return []RuntimeOverlayServer{}
	}
	cloned := make([]RuntimeOverlayServer, 0, len(source))
	for _, record := range source {
		copyRecord := record
		copyRecord.Args = append([]string(nil), record.Args...)
		copyRecord.Env = cloneStringMap(record.Env)
		copyRecord.Tools = append([]MetadataTool(nil), record.Tools...)
		cloned = append(cloned, copyRecord)
	}
	return cloned
}

func cloneStringMap(source map[string]string) map[string]string {
	if len(source) == 0 {
		return map[string]string{}
	}
	cloned := make(map[string]string, len(source))
	for key, value := range source {
		cloned[key] = value
	}
	return cloned
}
