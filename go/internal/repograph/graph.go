package repograph

/**
 * @file graph.go
 * @module go/internal/repograph
 *
 * WHAT: Repository graph service — builds a dependency/import graph of source code,
 *       enabling semantic code navigation, impact analysis, and code search.
 *
 * WHY: Code understanding is fundamental to AI-assisted development. Knowing which
 *      files import which, what functions are defined where, and what the dependency
 *      tree looks like enables intelligent code suggestions and refactoring.
 *
 * ADDED: v1.0.0-alpha.32
 */

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// NodeType represents the type of a graph node.
type NodeType string

const (
	NodeFile       NodeType = "file"
	NodeFunction   NodeType = "function"
	NodeTypeName   NodeType = "type"
	NodeInterface  NodeType = "interface"
	NodeImport     NodeType = "import"
	NodePackage    NodeType = "package"
)

// Node represents a node in the repository graph.
type Node struct {
	ID          string   `json:"id"`
	Type        NodeType `json:"type"`
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Package     string   `json:"package,omitempty"`
	Language    string   `json:"language,omitempty"`
	LineStart   int      `json:"lineStart,omitempty"`
	LineEnd     int      `json:"lineEnd,omitempty"`
	IsExported  bool     `json:"isExported"`
	DocComment  string   `json:"docComment,omitempty"`
}

// Edge represents a dependency between two nodes.
type Edge struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Type    string `json:"type"` // "imports", "calls", "implements", "extends", "references"
	Weight  int    `json:"weight"`
}

// Graph is the complete repository dependency graph.
type Graph struct {
	Nodes    map[string]*Node `json:"nodes"`
	Edges    []Edge           `json:"edges"`
	RootPath string           `json:"rootPath"`
	BuiltAt  time.Time        `json:"builtAt"`
	Stats    GraphStats       `json:"stats"`
}

// GraphStats contains summary statistics about the graph.
type GraphStats struct {
	TotalFiles     int `json:"totalFiles"`
	TotalFunctions int `json:"totalFunctions"`
	TotalTypes     int `json:"totalTypes"`
	TotalImports   int `json:"totalImports"`
	TotalEdges     int `json:"totalEdges"`
}

// RepoGraphService builds and queries repository graphs.
type RepoGraphService struct {
	goModule   string
	goModuleMu sync.Once
	root  string
	mu    sync.RWMutex
	graph *Graph
}

// NewRepoGraphService creates a new graph service for the given root.
func NewRepoGraphService(root string) *RepoGraphService {
	return &RepoGraphService{
		root: root,
	}
}

// isExcludedDir reports whether a directory is skipped by both Build passes
// (dependency, VCS, and generated trees that must never be indexed).
func isExcludedDir(name string) bool {
	switch strings.ToLower(name) {
	case "node_modules", ".git", ".hypernexus", "deploy-artifacts", "dist", "build", "coverage", "vendor",
		"__pycache__", ".next", ".cache", "target", "bin",
		"_disabled", "archive", "mcpimpl", ".turbo", ".next-dev", ".next-build":
		return true
	}
	return false
}

// Build scans the repository and builds the dependency graph.
func (rgs *RepoGraphService) Build(ctx context.Context) (*Graph, error) {
	graph := &Graph{
		Nodes:    make(map[string]*Node),
		RootPath: rgs.root,
		BuiltAt:  time.Now().UTC(),
	}

	// 1. First pass: index all files to build the node map
	fileCount := 0
	// 2500 covers the whole workspace's real source (measured 2026-11-14:
	// ~1600 files in apps/go/packages/addons/scripts after exclusions) at
	// ~40s background-build time, inside the 2-minute budget. The old 500
	// cap filled in walk order and never reached go/ or packages/.
	const maxFiles = 2500
	err := filepath.WalkDir(rgs.root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if d.IsDir() {
			if isExcludedDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs":
			fileCount++
			if fileCount > maxFiles {
				return filepath.SkipAll
			}
			relPath, _ := filepath.Rel(rgs.root, path)
			relPath = filepath.ToSlash(relPath)
			fileID := "file:" + relPath
			graph.Nodes[fileID] = &Node{
				ID:       fileID,
				Type:     NodeFile,
				Name:     filepath.Base(path),
				Path:     relPath,
				Language: languageFromExt(ext),
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// NOTE: the graph is published only AFTER both passes complete. Pass 2 keeps
	// writing the same Nodes/Edges maps, and publishing mid-build raced concurrent
	// readers (SearchSymbols et al.) with "fatal error: concurrent map iteration
	// and map write" — an unrecoverable runtime fatal that killed the whole kernel.

	// 2. Second pass: parse content and resolve imports
	err = filepath.WalkDir(rgs.root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if isExcludedDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		switch ext {
		case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".rs":
			relPath, _ := filepath.Rel(rgs.root, path)
			relPath = filepath.ToSlash(relPath)
			// Only parse files indexed in pass 1: this keeps the parse pass
			// inside the same exclusions and maxFiles bound. Walking the
			// whole tree again (node_modules included) made Build exceed
			// the background-build timeout on large workspaces.
			if _, indexed := graph.Nodes["file:"+relPath]; !indexed {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			if len(data) > 500*1024 {
				return nil
			}

			switch ext {
			case ".go":
				rgs.indexGoFile(graph, relPath, string(data))
			case ".ts", ".tsx", ".js", ".jsx":
				rgs.indexTSFile(graph, relPath, string(data))
			case ".py":
				rgs.indexPythonFile(graph, relPath, string(data))
			case ".rs":
				rgs.indexRustFile(graph, relPath, string(data))
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	// Calculate stats
	graph.Stats = GraphStats{
		TotalFiles:     rgs.countByType(graph, NodeFile),
		TotalFunctions: rgs.countByType(graph, NodeFunction),
		TotalTypes:     rgs.countByType(graph, NodeTypeName),
		TotalImports:   rgs.countByType(graph, NodeImport),
		TotalEdges:     len(graph.Edges),
	}

	// Publish the fully-built graph atomically.
	rgs.mu.Lock()
	rgs.graph = graph
	rgs.mu.Unlock()

	return graph, nil
}

func (rgs *RepoGraphService) GetNodeByID(id string) *Node {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()
	if rgs.graph == nil {
		return nil
	}
	return rgs.graph.Nodes[id]
}

// GraphSummary describes RepoGraph readiness and aggregate counts without
// serializing the full multi-megabyte node/edge payload.
type GraphSummary struct {
	Ready       bool       `json:"ready"`
	Built       bool       `json:"built"`
	RootPath    string     `json:"rootPath"`
	BuiltAt     *time.Time `json:"builtAt,omitempty"`
	FileCount   int        `json:"fileCount"`
	SymbolCount int        `json:"symbolCount"`
	EdgeCount   int        `json:"edgeCount"`
	Stats       GraphStats `json:"stats"`
}

func (rgs *RepoGraphService) GetStats() GraphStats {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()
	if rgs.graph == nil {
		return GraphStats{}
	}
	return rgs.graph.Stats
}

func (rgs *RepoGraphService) GetSummary() GraphSummary {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()
	if rgs.graph == nil {
		return GraphSummary{
			Ready:    false,
			Built:    false,
			RootPath: rgs.root,
		}
	}
	builtAt := rgs.graph.BuiltAt
	stats := rgs.graph.Stats
	return GraphSummary{
		Ready:       true,
		Built:       true,
		RootPath:    rgs.graph.RootPath,
		BuiltAt:     &builtAt,
		FileCount:   stats.TotalFiles,
		SymbolCount: stats.TotalFunctions + stats.TotalTypes,
		EdgeCount:   stats.TotalEdges,
		Stats:       stats,
	}
}

func (rgs *RepoGraphService) FindDefinitions(symbolName string) []*Node {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()

	if rgs.graph == nil {
		return nil
	}

	var defs []*Node
	for _, node := range rgs.graph.Nodes {
		if node.Type != NodeFile && node.Type != NodeImport && node.Name == symbolName {
			defs = append(defs, node)
		}
	}
	return defs
}

func (rgs *RepoGraphService) GetImpactAnalysis(filePath string) []string {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()

	if rgs.graph == nil {
		return nil
	}

	fileID := "file:" + filePath
	impacted := make(map[string]bool)
	var queue []string

	// Start with files that directly import the target file
	for _, edge := range rgs.graph.Edges {
		if edge.To == fileID && edge.Type == "imports" {
			if _, exists := impacted[edge.From]; !exists {
				impacted[edge.From] = true
				queue = append(queue, edge.From)
			}
		}
	}

	// Breadth-First Search to find all transitive dependents
	head := 0
	for head < len(queue) {
		current := queue[head]
		head++

		for _, edge := range rgs.graph.Edges {
			if edge.To == current && edge.Type == "imports" {
				if _, exists := impacted[edge.From]; !exists {
					impacted[edge.From] = true
					queue = append(queue, edge.From)
				}
			}
		}
	}

	var results []string
	for id := range impacted {
		if node, ok := rgs.graph.Nodes[id]; ok && node.Type == NodeFile {
			results = append(results, node.Path)
		}
	}
	sort.Strings(results)
	return results
}

func (rgs *RepoGraphService) GetCircularDependencies() [][]string {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()

	if rgs.graph == nil {
		return nil
	}

	var cycles [][]string
	visited := make(map[string]bool)
	stack := make(map[string]bool)
	var path []string

	var dfs func(u string)
	dfs = func(u string) {
		visited[u] = true
		stack[u] = true
		path = append(path, u)

		for _, edge := range rgs.graph.Edges {
			if edge.From == u && edge.Type == "imports" {
				v := edge.To
				if !visited[v] {
					dfs(v)
				} else if stack[v] {
					// Cycle detected
					var cycle []string
					found := false
					for _, node := range path {
						if node == v {
							found = true
						}
						if found {
							cycle = append(cycle, node)
						}
					}
					cycle = append(cycle, v)
					cycles = append(cycles, cycle)
				}
			}
		}

		stack[u] = false
		path = path[:len(path)-1]
	}

	for id, node := range rgs.graph.Nodes {
		if node.Type == NodeFile && !visited[id] {
			dfs(id)
		}
	}

	return cycles
}

// GetGraph returns the current graph, building it if necessary.
func (rgs *RepoGraphService) GetGraph() *Graph {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()
	return rgs.graph
}

// FindReferences finds all nodes and call/usage sites that reference the given symbol.
func (rgs *RepoGraphService) FindReferences(symbolName string) []*Node {
	symbolName = strings.TrimSpace(symbolName)
	if symbolName == "" {
		return nil
	}

	rgs.mu.RLock()
	if rgs.graph == nil {
		rgs.mu.RUnlock()
		return nil
	}

	var refs []*Node
	seen := make(map[string]bool)
	defLines := make(map[string]bool)
	var targets []string
	fileSymbols := make(map[string][]*Node)
	var fileNodes []*Node

	for id, node := range rgs.graph.Nodes {
		if node.Type == NodeFile {
			fileNodes = append(fileNodes, node)
			continue
		}
		if node.Type == NodeImport {
			continue
		}
		fileSymbols[node.Path] = append(fileSymbols[node.Path], node)
		if node.Name == symbolName {
			targets = append(targets, id)
			if node.LineStart > 0 {
				defLines[node.Path+":"+itoa(node.LineStart)] = true
			}
		}
	}

	// 1. Include explicit graph edges pointing directly to target symbol IDs.
	for _, targetID := range targets {
		for _, edge := range rgs.graph.Edges {
			if edge.To == targetID {
				if fromNode, ok := rgs.graph.Nodes[edge.From]; ok && !seen[edge.From] {
					refs = append(refs, fromNode)
					seen[edge.From] = true
				}
			}
		}
	}
	root := rgs.root
	rgs.mu.RUnlock()

	if root == "" || len(fileNodes) == 0 {
		return refs
	}

	sort.Slice(fileNodes, func(i, j int) bool {
		return fileNodes[i].Path < fileNodes[j].Path
	})
	for p := range fileSymbols {
		syms := fileSymbols[p]
		sort.Slice(syms, func(i, j int) bool {
			return syms[i].LineStart < syms[j].LineStart
		})
	}

	wordRe, err := regexp.Compile(`\b` + regexp.QuoteMeta(symbolName) + `\b`)
	if err != nil {
		return refs
	}

	const maxRefs = 200
	for _, fNode := range fileNodes {
		if len(refs) >= maxRefs {
			break
		}
		absPath := filepath.Join(root, filepath.FromSlash(fNode.Path))
		raw, readErr := os.ReadFile(absPath)
		if readErr != nil {
			continue
		}
		content := string(raw)
		if !strings.Contains(content, symbolName) {
			continue
		}

		scanner := bufio.NewScanner(strings.NewReader(content))
		lineNum := 0
		for scanner.Scan() && len(refs) < maxRefs {
			lineNum++
			line := scanner.Text()
			if !strings.Contains(line, symbolName) {
				continue
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "* ") {
				continue
			}
			lineKey := fNode.Path + ":" + itoa(lineNum)
			if defLines[lineKey] {
				continue
			}
			if !wordRe.MatchString(line) {
				continue
			}
			refID := lineKey + "#" + symbolName
			if seen[refID] {
				continue
			}
			seen[refID] = true

			enclosingName := symbolName
			refType := NodeType("reference")
			for _, sym := range fileSymbols[fNode.Path] {
				if sym.LineStart <= lineNum {
					enclosingName = sym.Name
					refType = sym.Type
				} else {
					break
				}
			}
			snippet := trimmed
			if len(snippet) > 140 {
				snippet = snippet[:140]
			}
			refs = append(refs, &Node{
				ID:         refID,
				Type:       refType,
				Name:       enclosingName,
				Path:       fNode.Path,
				Package:    fNode.Package,
				Language:   fNode.Language,
				LineStart:  lineNum,
				DocComment: snippet,
			})
		}
	}

	return refs
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// FindDependents returns all files that depend on the given file.
func (rgs *RepoGraphService) FindDependents(filePath string) []string {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()

	if rgs.graph == nil {
		return nil
	}

	fileID := "file:" + filePath
	var dependents []string
	seen := make(map[string]bool)

	var walk func(id string)
	walk = func(id string) {
		for _, edge := range rgs.graph.Edges {
			if edge.To == id && !seen[edge.From] {
				seen[edge.From] = true
				if node := rgs.graph.Nodes[edge.From]; node != nil && node.Type == NodeFile {
					dependents = append(dependents, node.Path)
				}
				walk(edge.From)
			}
		}
	}

	walk(fileID)
	return dependents
}

// SearchSymbols finds symbols matching a query, ranking exact matches ahead of
// prefix matches and substring matches so Go map iteration order never hides
// an exact definition under a small limit.
func (rgs *RepoGraphService) SearchSymbols(query string, limit int) []*Node {
	rgs.mu.RLock()
	defer rgs.mu.RUnlock()

	if rgs.graph == nil {
		return nil
	}
	if limit <= 0 {
		limit = 50
	}

	q := strings.ToLower(strings.TrimSpace(query))

	// Multi-token phrase queries (e.g. "plugin hooks" from agents) can never
	// substring-match a single symbol name, so they returned [] even though
	// each token matches symbols. Rank by how many tokens hit the name or
	// path instead: more token hits first, deterministic order within a tier.
	if tokens := strings.Fields(q); len(tokens) > 1 {
		type scoredNode struct {
			node *Node
			hits int
			nameHit bool
		}
		var scored []scoredNode
		for _, node := range rgs.graph.Nodes {
			if node.Type == NodeFile || node.Type == NodeImport {
				continue
			}
			lowerName := strings.ToLower(node.Name)
			lowerPath := strings.ToLower(node.Path)
			hits := 0
			nameHit := false
			for _, tok := range tokens {
				if strings.Contains(lowerName, tok) {
					hits++
					nameHit = true
				} else if strings.Contains(lowerPath, tok) {
					hits++
				}
			}
			if hits > 0 {
				scored = append(scored, scoredNode{node: node, hits: hits, nameHit: nameHit})
			}
		}
		sort.Slice(scored, func(i, j int) bool {
			if scored[i].hits != scored[j].hits {
				return scored[i].hits > scored[j].hits
			}
			if scored[i].nameHit != scored[j].nameHit {
				return scored[i].nameHit
			}
			if scored[i].node.Name != scored[j].node.Name {
				return scored[i].node.Name < scored[j].node.Name
			}
			if scored[i].node.Path != scored[j].node.Path {
				return scored[i].node.Path < scored[j].node.Path
			}
			return scored[i].node.LineStart < scored[j].node.LineStart
		})
		if len(scored) > limit {
			scored = scored[:limit]
		}
		results := make([]*Node, len(scored))
		for i, m := range scored {
			results[i] = m.node
		}
		return results
	}

	type rankedNode struct {
		node *Node
		tier int
	}
	var matches []rankedNode

	for _, node := range rgs.graph.Nodes {
		if node.Type == NodeFile || node.Type == NodeImport {
			continue
		}
		lowerName := strings.ToLower(node.Name)
		if q == "" {
			matches = append(matches, rankedNode{node: node, tier: 2})
			continue
		}
		switch {
		case lowerName == q:
			matches = append(matches, rankedNode{node: node, tier: 0})
		case strings.HasPrefix(lowerName, q):
			matches = append(matches, rankedNode{node: node, tier: 1})
		case strings.Contains(lowerName, q):
			matches = append(matches, rankedNode{node: node, tier: 2})
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].tier != matches[j].tier {
			return matches[i].tier < matches[j].tier
		}
		if matches[i].node.Name != matches[j].node.Name {
			return matches[i].node.Name < matches[j].node.Name
		}
		if matches[i].node.Path != matches[j].node.Path {
			return matches[i].node.Path < matches[j].node.Path
		}
		return matches[i].node.LineStart < matches[j].node.LineStart
	})

	if len(matches) > limit {
		matches = matches[:limit]
	}
	results := make([]*Node, len(matches))
	for i, m := range matches {
		results[i] = m.node
	}
	return results
}

var (
	goFuncRe    = regexp.MustCompile(`^func\s+(?:\([^)]+\)\s+)?(\w+)`)
	goTypeRe    = regexp.MustCompile(`^type\s+(\w+)\s+(struct|interface)`)
	goImportRe  = regexp.MustCompile(`^\s*"([^"]+)"`)
	goPackageRe = regexp.MustCompile(`^package\s+(\w+)`)

	tsFuncRe      = regexp.MustCompile(`(?:export\s+)?(?:async\s+)?function\s+(\w+)`)
	tsClassRe     = regexp.MustCompile(`(?:export\s+)?(?:abstract\s+)?class\s+(\w+)`)
	tsInterfaceRe = regexp.MustCompile(`(?:export\s+)?interface\s+(\w+)`)
	tsImportRe    = regexp.MustCompile(`import.*from\s+['"]([^'"]+)['"]`)

	pyFuncRe   = regexp.MustCompile(`^def\s+(\w+)`)
	pyClassRe  = regexp.MustCompile(`^class\s+(\w+)`)
	pyImportRe = regexp.MustCompile(`^import\s+([\w\.]+)|^from\s+([\w\.]+)\s+import\s+([\w\.]+)|^from\s+(\.)\s+import\s+([\w\.]+)`)

	rsFuncRe   = regexp.MustCompile(`(?:pub\s+)?fn\s+(\w+)`)
	rsStructRe = regexp.MustCompile(`(?:pub\s+)?struct\s+(\w+)`)
	rsModRe    = regexp.MustCompile(`(?:pub\s+)?mod\s+(\w+);`)
	rsUseRe    = regexp.MustCompile(`^use\s+([\w\:]+)(?::{([\w\s,]+)})?;`)

	tsAbsoluteImportRe = regexp.MustCompile(`^@/|^\w`)
	// RsAbsoluteImportRe helps identify external crates vs internal modules
	rsAbsoluteImportRe = regexp.MustCompile(`^(?:std|core|alloc|serde|tokio|anyhow|axum|reqwest|sqlx)::`)
)

func (rgs *RepoGraphService) resolveTSImport(g *Graph, currentFile, importPath string) string {
	if tsAbsoluteImportRe.MatchString(importPath) {
		return "import:" + importPath
	}

	dir := filepath.Dir(currentFile)
	target := filepath.ToSlash(filepath.Clean(filepath.Join(dir, importPath)))

	// Try extensions
	extensions := []string{".ts", ".tsx", ".js", ".jsx", "/index.ts", "/index.tsx"}
	for _, ext := range extensions {
		fullPath := target + ext
		if g != nil {
			if _, ok := g.Nodes["file:"+fullPath]; ok {
				return "file:" + fullPath
			}
		}
	}

	return "import:" + importPath
}

func (rgs *RepoGraphService) resolvePythonRelativeImport(g *Graph, relPath, dots, modName string) string {
	dir := filepath.Dir(relPath)
	if dir == "." {
		dir = ""
	}

	// Calculate how many levels to go up
	// dots is something like ".", "..", "..."
	levels := len(dots)
	current := dir
	for i := 1; i < levels; i++ {
		if current == "" || current == "." {
			break
		}
		current = filepath.Dir(current)
		if current == "." {
			current = ""
		}
	}

	targetPath := strings.ReplaceAll(modName, ".", "/")
	fullTarget := targetPath
	if current != "" {
		fullTarget = filepath.ToSlash(filepath.Clean(filepath.Join(current, targetPath)))
	}

	extensions := []string{".py", "/__init__.py"}
	for _, ext := range extensions {
		fullPath := fullTarget + ext
		if g != nil {
			if _, ok := g.Nodes["file:"+fullPath]; ok {
				return "file:" + fullPath
			}
		}
	}

	// Special case: if we are importing a module name that is a file in that target dir
	if g != nil && current != "" {
		checkPath := filepath.ToSlash(filepath.Join(current, modName+".py"))
		if _, ok := g.Nodes["file:"+checkPath]; ok {
			return "file:" + checkPath
		}
	}

	return "import:" + dots + modName
}

func (rgs *RepoGraphService) indexGoFile(graph *Graph, relPath, content string) {
	fileID := "file:" + relPath
	pkgName := ""

	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNum := 0
	inImportBlock := false

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		// Package
		if matches := goPackageRe.FindStringSubmatch(line); len(matches) > 1 {
			pkgName = matches[1]
			if file := graph.Nodes[fileID]; file != nil {
				file.Package = pkgName
			}
		}

		// Imports
		if strings.HasPrefix(strings.TrimSpace(line), "import (") {
			inImportBlock = true
			continue
		}
		if inImportBlock {
			if strings.TrimSpace(line) == ")" {
				inImportBlock = false
				continue
			}
			if matches := goImportRe.FindStringSubmatch(line); len(matches) > 1 {
				target := rgs.resolveGoImport(graph, matches[1])
				graph.Edges = append(graph.Edges, Edge{
					From: fileID, To: target, Type: "imports",
				})
			}
			continue
		}
		if matches := regexp.MustCompile(`import\s+"([^"]+)"`).FindStringSubmatch(line); len(matches) > 1 {
			target := rgs.resolveGoImport(graph, matches[1])
			graph.Edges = append(graph.Edges, Edge{
				From: fileID, To: target, Type: "imports",
			})
		}

		// Functions
		if matches := goFuncRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			exported := name[0] >= 'A' && name[0] <= 'Z'
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeFunction,
				Name:       name,
				Path:       relPath,
				Package:    pkgName,
				LineStart:  lineNum,
				IsExported: exported,
				Language:   "go",
			}
		}

		// Types
		if matches := goTypeRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			nodeType := NodeTypeName
			if matches[2] == "interface" {
				nodeType = NodeInterface
			}
			exported := name[0] >= 'A' && name[0] <= 'Z'
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       nodeType,
				Name:       name,
				Path:       relPath,
				Package:    pkgName,
				LineStart:  lineNum,
				IsExported: exported,
				Language:   "go",
			}
		}
	}
}

func (rgs *RepoGraphService) indexTSFile(graph *Graph, relPath, content string) {
	fileID := "file:" + relPath

	// Imports
	for _, match := range tsImportRe.FindAllStringSubmatch(content, -1) {
		if len(match) > 1 {
			target := rgs.resolveTSImport(graph, relPath, match[1])
			graph.Edges = append(graph.Edges, Edge{
				From: fileID, To: target, Type: "imports",
			})
		}
	}

	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		if matches := tsFuncRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			exported := strings.Contains(line, "export")
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeFunction,
				Name:       name,
				Path:       relPath,
				LineStart:  lineNum,
				IsExported: exported,
				Language:   "typescript",
			}
		}

		if matches := tsClassRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeTypeName,
				Name:       name,
				Path:       relPath,
				LineStart:  lineNum,
				IsExported: strings.Contains(line, "export"),
				Language:   "typescript",
			}
		}

		if matches := tsInterfaceRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeInterface,
				Name:       name,
				Path:       relPath,
				LineStart:  lineNum,
				IsExported: strings.Contains(line, "export"),
				Language:   "typescript",
			}
		}
	}
}

func (rgs *RepoGraphService) indexPythonFile(graph *Graph, relPath, content string) {
	fileID := "file:" + relPath

	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		
		// Skip empty lines or comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Generalized relative import regex: from ... import X
		relMultiDotRe := regexp.MustCompile(`^from\s+(\.+)([\w\.]*)\s+import\s+([\w\.,\s\(\)]+)`)
		if matches := relMultiDotRe.FindStringSubmatch(line); len(matches) > 3 {
			dots := matches[1]
			modName := matches[2]
			if modName != "" && strings.HasPrefix(modName, ".") {
				// handle from ..mod import x
				modName = strings.TrimPrefix(modName, ".")
			}
			symbolList := matches[3]
			
			// Clean symbol list (handle 'import (a, b)' or 'import a, b')
			symbolList = strings.Trim(symbolList, "()")
			symbols := strings.Split(symbolList, ",")
			
			for _, s := range symbols {
				symbol := strings.TrimSpace(s)
				if symbol == "" {
					continue
				}
				// Handle 'as' alias
				if strings.Contains(symbol, " as ") {
					symbol = strings.Fields(symbol)[0]
				}

				effectiveMod := modName
				if effectiveMod == "" {
					effectiveMod = symbol
				}

				target := rgs.resolvePythonRelativeImport(graph, relPath, dots, effectiveMod)
				graph.Edges = append(graph.Edges, Edge{
					From: fileID, To: target, Type: "imports",
				})
			}
			continue
		}

		if matches := pyImportRe.FindStringSubmatch(line); len(matches) > 0 {
			mod := ""
			if matches[1] != "" { // import x
				mod = matches[1]
			} else if matches[2] != "" { // from x import y
				mod = matches[2]
			}
			
			if mod != "" {
				graph.Edges = append(graph.Edges, Edge{
					From: fileID, To: "import:" + mod, Type: "imports",
				})
			}
		}

		if matches := pyFuncRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			exported := !strings.HasPrefix(name, "_")
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeFunction,
				Name:       name,
				Path:       relPath,
				LineStart:  lineNum,
				IsExported: exported,
				Language:   "python",
			}
		}

		if matches := pyClassRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeTypeName,
				Name:       name,
				Path:       relPath,
				LineStart:  lineNum,
				IsExported: !strings.HasPrefix(name, "_"),
				Language:   "python",
			}
		}
	}
}

func (rgs *RepoGraphService) indexRustFile(graph *Graph, relPath, content string) {
	fileID := "file:" + relPath

	scanner := bufio.NewScanner(strings.NewReader(content))
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		// Skip comments and empty lines
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") {
			continue
		}

		// Rust 'mod' resolution
		if matches := rsModRe.FindStringSubmatch(line); len(matches) > 1 {
			modName := matches[1]
			target := rgs.resolveRustPath(graph, relPath, modName)
			graph.Edges = append(graph.Edges, Edge{
				From: fileID, To: target, Type: "imports",
			})
		}

		// Rust 'use' resolution
		if matches := rsUseRe.FindStringSubmatch(line); len(matches) > 0 {
			basePath := matches[1]
			target := rgs.resolveRustPath(graph, relPath, basePath)
			graph.Edges = append(graph.Edges, Edge{
				From: fileID, To: target, Type: "imports",
			})
		}

		if matches := rsFuncRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			exported := strings.Contains(line, "pub")
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeFunction,
				Name:       name,
				Path:       relPath,
				LineStart:  lineNum,
				IsExported: exported,
				Language:   "rust",
			}
		}

		if matches := rsStructRe.FindStringSubmatch(line); len(matches) > 1 {
			name := matches[1]
			exported := strings.Contains(line, "pub")
			graph.Nodes[relPath+"#"+name] = &Node{
				ID:         relPath + "#" + name,
				Type:       NodeTypeName,
				Name:       name,
				Path:       relPath,
				LineStart:  lineNum,
				IsExported: exported,
				Language:   "rust",
			}
		}
	}
}

func (rgs *RepoGraphService) resolveRustPath(g *Graph, currentFile, rustPath string) string {
	if rsAbsoluteImportRe.MatchString(rustPath) {
		return "import:" + rustPath
	}
	dir := filepath.Dir(currentFile)
	if dir == "." {
		dir = ""
	}
	parts := strings.Split(rustPath, "::")
	
	if len(parts) == 0 {
		return "import:" + rustPath
	}

	targetDir := dir
	startIdx := 0

	if parts[0] == "crate" {
		// Find the root of the current package (look for Cargo.toml or just go to monorepo root)
		// For now, in our monorepo structure, we'll try to find 'src' parent or just use root
		targetDir = ""
		if strings.Contains(dir, "src") {
			targetDir = strings.Split(dir, "src")[0]
		}
		startIdx = 1
	} else if parts[0] == "super" {
		targetDir = filepath.Dir(dir)
		if targetDir == "." {
			targetDir = ""
		}
		startIdx = 1
	} else if parts[0] == "self" {
		targetDir = dir
		startIdx = 1
	}

	// Build the path from remaining parts
	remaining := parts[startIdx:]
	if len(remaining) == 0 {
		// e.g. use crate;
		target := filepath.ToSlash(targetDir)
		extensions := []string{"/lib.rs", "/main.rs"}
		for _, ext := range extensions {
			if _, ok := g.Nodes["file:"+target+ext]; ok {
				return "file:" + target + ext
			}
		}
		return "import:" + rustPath
	}

	target := filepath.ToSlash(filepath.Clean(filepath.Join(targetDir, filepath.Join(remaining...))))

	extensions := []string{".rs", "/mod.rs", "/lib.rs", "/main.rs"}
	for _, ext := range extensions {
		fullPath := target + ext
		if g != nil {
			if _, ok := g.Nodes["file:"+fullPath]; ok {
				return "file:" + fullPath
			}
		}
	}

	return "import:" + rustPath
}

// --- Helpers ---

func languageFromExt(ext string) string {
	switch ext {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	default:
		return "unknown"
	}
}

func (rgs *RepoGraphService) countByType(graph *Graph, nodeType NodeType) int {
	count := 0
	for _, node := range graph.Nodes {
		if node.Type == nodeType {
			count++
		}
	}
	return count
}

// Ensure sort import is available
var _ = sort.Ints
