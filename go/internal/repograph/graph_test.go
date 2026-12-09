package repograph

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoGraphBuild(t *testing.T) {
	tempDir := t.TempDir()

	// Create a dummy Go file
	goFile := filepath.Join(tempDir, "main.go")
	goContent := `package main
import "fmt"
func Main() {
	fmt.Println("Hello")
}
type Config struct {
	ID string
}
`
	if err := os.WriteFile(goFile, []byte(goContent), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a dummy TS file
	tsFile := filepath.Join(tempDir, "index.ts")
	tsContent := `import { some } from "./other";
export function hello() {
	return "world";
}
export interface User {
	id: string;
}
`
	if err := os.WriteFile(tsFile, []byte(tsContent), 0644); err != nil {
		t.Fatal(err)
	}

	rgs := NewRepoGraphService(tempDir)
	graph, err := rgs.Build(context.Background())
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	if graph.Stats.TotalFiles != 2 {
		t.Errorf("Expected 2 files, got %d", graph.Stats.TotalFiles)
	}

	// Verify Go symbols
	foundMain := false
	foundConfig := false
	for _, node := range graph.Nodes {
		if node.Name == "Main" && node.Type == NodeFunction && node.Language == "go" {
			foundMain = true
		}
		if node.Name == "Config" && node.Type == NodeTypeName && node.Language == "go" {
			foundConfig = true
		}
	}

	if !foundMain {
		t.Error("Did not find Go function 'Main'")
	}
	if !foundConfig {
		t.Error("Did not find Go type 'Config'")
	}

	// Verify TS symbols
	foundHello := false
	foundUser := false
	for _, node := range graph.Nodes {
		if node.Name == "hello" && node.Type == NodeFunction && node.Language == "typescript" {
			foundHello = true
		}
		if node.Name == "User" && node.Type == NodeInterface && node.Language == "typescript" {
			foundUser = true
		}
	}

	if !foundHello {
		t.Error("Did not find TS function 'hello'")
	}
	if !foundUser {
		t.Error("Did not find TS interface 'User'")
	}

	// Verify imports
	foundGoImport := false
	foundTSImport := false
	for _, edge := range graph.Edges {
		if edge.To == "import:fmt" || edge.To == "import:std/fmt" {
			foundGoImport = true
		}
		if edge.To == "import:./other" {
			foundTSImport = true
		}
	}

	if !foundGoImport {
		t.Error("Did not find Go import 'fmt'")
	}
	if !foundTSImport {
		t.Error("Did not find TS import './other'")
	}
}

func TestRepoGraphTSResolution(t *testing.T) {
	tempDir := t.TempDir()

	// Create structure:
	// src/index.ts -> imports ./util
	// src/util.ts
	
	srcDir := filepath.Join(tempDir, "src")
	os.MkdirAll(srcDir, 0755)
	
	os.WriteFile(filepath.Join(srcDir, "util.ts"), []byte("export function util() {}"), 0644)
	os.WriteFile(filepath.Join(srcDir, "index.ts"), []byte("import { util } from './util'"), 0644)

	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())

	foundResolved := false
	for _, edge := range graph.Edges {
		if edge.From == "file:src/index.ts" && edge.To == "file:src/util.ts" {
			foundResolved = true
		}
	}

	if !foundResolved {
		t.Error("TS relative import was not resolved to file:src/util.ts")
	}
}

func TestRepoGraphPythonResolution(t *testing.T) {
	tempDir := t.TempDir()

	// Create structure:
	// pkg/main.py -> from . import helper
	// pkg/helper.py
	
	pkgDir := filepath.Join(tempDir, "pkg")
	os.MkdirAll(pkgDir, 0755)
	
	os.WriteFile(filepath.Join(pkgDir, "helper.py"), []byte("def help(): pass"), 0644)
	os.WriteFile(filepath.Join(pkgDir, "main.py"), []byte("from . import helper"), 0644)

	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())

	foundResolved := false
	for _, edge := range graph.Edges {
		if edge.From == "file:pkg/main.py" && edge.To == "file:pkg/helper.py" {
			foundResolved = true
		}
	}

	if !foundResolved {
		t.Logf("Edges found: %v", graph.Edges)
		t.Error("Python relative import was not resolved to file:pkg/helper.py")
	}
}

func TestRepoGraphPythonParentResolution(t *testing.T) {
	tempDir := t.TempDir()

	// Create structure:
	// pkg/sub/main.py -> from .. import base
	// pkg/base.py
	
	pkgDir := filepath.Join(tempDir, "pkg")
	subDir := filepath.Join(pkgDir, "sub")
	os.MkdirAll(subDir, 0755)
	
	os.WriteFile(filepath.Join(pkgDir, "base.py"), []byte("def base(): pass"), 0644)
	os.WriteFile(filepath.Join(subDir, "main.py"), []byte("from .. import base"), 0644)

	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())

	foundResolved := false
	for _, edge := range graph.Edges {
		if edge.From == "file:pkg/sub/main.py" && edge.To == "file:pkg/base.py" {
			foundResolved = true
		}
	}

	if !foundResolved {
		t.Logf("Edges found: %v", graph.Edges)
		t.Error("Python parent relative import was not resolved to file:pkg/base.py")
	}
}

func TestRepoGraphPythonSiblingModResolution(t *testing.T) {
	tempDir := t.TempDir()

	// Create structure:
	// pkg/sub/main.py -> from ..other import tool
	// pkg/other.py
	
	pkgDir := filepath.Join(tempDir, "pkg")
	subDir := filepath.Join(pkgDir, "sub")
	os.MkdirAll(subDir, 0755)
	
	os.WriteFile(filepath.Join(pkgDir, "other.py"), []byte("def tool(): pass"), 0644)
	os.WriteFile(filepath.Join(subDir, "main.py"), []byte("from ..other import tool"), 0644)

	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())

	foundResolved := false
	for _, edge := range graph.Edges {
		if edge.From == "file:pkg/sub/main.py" && edge.To == "file:pkg/other.py" {
			foundResolved = true
		}
	}

	if !foundResolved {
		t.Logf("Edges found: %v", graph.Edges)
		t.Error("Python sibling relative import was not resolved to file:pkg/other.py")
	}
}

func TestRepoGraphRustResolution(t *testing.T) {
	tempDir := t.TempDir()

	// Create structure:
	// src/lib.rs
	// src/models.rs
	// src/main.rs -> use crate::models; use super::something (invalid here but testable)
	
	srcDir := filepath.Join(tempDir, "src")
	os.MkdirAll(srcDir, 0755)
	
	os.WriteFile(filepath.Join(srcDir, "models.rs"), []byte("pub struct User {}"), 0644)
	os.WriteFile(filepath.Join(srcDir, "main.rs"), []byte("use crate::src::models;"), 0644)

	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())

	foundResolved := false
	for _, edge := range graph.Edges {
		if edge.From == "file:src/main.rs" && edge.To == "file:src/models.rs" {
			foundResolved = true
		}
	}

	if !foundResolved {
		t.Logf("Edges found: %v", graph.Edges)
		t.Error("Rust 'use crate' import was not resolved to file:src/models.rs")
	}
}

func TestRepoGraphSearch(t *testing.T) {
	tempDir := t.TempDir()
	os.WriteFile(filepath.Join(tempDir, "a.go"), []byte("package a\nfunc SearchMe() {}"), 0644)
	
	rgs := NewRepoGraphService(tempDir)
	_, _ = rgs.Build(context.Background())

	results := rgs.SearchSymbols("Search", 10)
	if len(results) != 1 || results[0].Name != "SearchMe" {
		t.Errorf("Search failed, got %v", results)
	}
}

func TestRepoGraphSearchMultiTokenPhrase(t *testing.T) {
	tempDir := t.TempDir()
	os.WriteFile(filepath.Join(tempDir, "a.go"), []byte("package a\nfunc PluginHooks() {}\nfunc PluginLoader() {}\nfunc HooksRunner() {}\nfunc Unrelated() {}"), 0644)

	rgs := NewRepoGraphService(tempDir)
	_, _ = rgs.Build(context.Background())

	// A phrase query can never substring-match one symbol name; it must
	// still return the symbols its tokens match, most token hits first.
	results := rgs.SearchSymbols("plugin hooks", 10)
	if len(results) == 0 {
		t.Fatal("multi-token phrase search returned no results")
	}
	if results[0].Name != "PluginHooks" {
		t.Errorf("expected PluginHooks (2 token hits) first, got %v", results[0].Name)
	}
	for _, r := range results {
		if r.Name == "Unrelated" {
			t.Errorf("Unrelated must not match 'plugin hooks'")
		}
	}
	// Single-token behavior is unchanged.
	single := rgs.SearchSymbols("PluginLoader", 10)
	if len(single) != 1 || single[0].Name != "PluginLoader" {
		t.Errorf("single-token exact search regressed, got %v", single)
	}
}

func TestRepoGraphCircularDependency(t *testing.T) {
	tempDir := t.TempDir()

	// Create structure:
	// a.go imports b.go
	// b.go imports a.go
	
	os.WriteFile(filepath.Join(tempDir, "a.go"), []byte("package a\nimport \"b\"\nfunc A() {}"), 0644)
	os.WriteFile(filepath.Join(tempDir, "b.go"), []byte("package b\nimport \"a\"\nfunc B() {}"), 0644)

	// Mock resolver to force circularity in test
	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())
	
	// Manually add edges for test simplicity
	graph.Edges = append(graph.Edges, Edge{From: "file:a.go", To: "file:b.go", Type: "imports"})
	graph.Edges = append(graph.Edges, Edge{From: "file:b.go", To: "file:a.go", Type: "imports"})

	cycles := rgs.GetCircularDependencies()
	if len(cycles) == 0 {
		t.Error("Failed to detect circular dependency")
	}
}

func TestRepoGraphImpactAnalysis(t *testing.T) {
	tempDir := t.TempDir()

	// Create chain: a -> b -> c
	os.WriteFile(filepath.Join(tempDir, "c.go"), []byte("package c"), 0644)
	os.WriteFile(filepath.Join(tempDir, "b.go"), []byte("package b\nimport \"c\""), 0644)
	os.WriteFile(filepath.Join(tempDir, "a.go"), []byte("package a\nimport \"b\""), 0644)

	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())
	
	// Mock resolution
	graph.Edges = append(graph.Edges, Edge{From: "file:b.go", To: "file:c.go", Type: "imports"})
	graph.Edges = append(graph.Edges, Edge{From: "file:a.go", To: "file:b.go", Type: "imports"})

	impacted := rgs.GetImpactAnalysis("c.go")
	
	foundA := false
	foundB := false
	for _, p := range impacted {
		if p == "a.go" { foundA = true }
		if p == "b.go" { foundB = true }
	}

	if !foundA || !foundB {
		t.Errorf("Impact analysis failed, expected [a.go b.go], got %v", impacted)
	}
}

func TestRepoGraphFindDefinitions(t *testing.T) {
	tempDir := t.TempDir()

	os.WriteFile(filepath.Join(tempDir, "a.go"), []byte("package a\nfunc MyFunc() {}"), 0644)

	rgs := NewRepoGraphService(tempDir)
	_, _ = rgs.Build(context.Background())

	defs := rgs.FindDefinitions("MyFunc")
	if len(defs) == 0 || defs[0].Name != "MyFunc" {
		t.Error("Failed to find definition for MyFunc")
	}
}

func TestRepoGraphFindReferences(t *testing.T) {
	tempDir := t.TempDir()

	os.WriteFile(filepath.Join(tempDir, "a.go"), []byte("package a\nfunc MyFunc() {}"), 0644)

	rgs := NewRepoGraphService(tempDir)
	graph, _ := rgs.Build(context.Background())
	
	// Manually add a call reference for test
	// We need to ensure the target node exists in the graph nodes map
	// The node MUST have the correct type and name to be found as a target
	graph.Nodes["a.go#MyFunc"] = &Node{ID: "a.go#MyFunc", Name: "MyFunc", Type: NodeFunction}
	graph.Nodes["file:b.go"] = &Node{ID: "file:b.go", Name: "b.go", Type: NodeFile}
	graph.Edges = append(graph.Edges, Edge{From: "file:b.go", To: "a.go#MyFunc", Type: "calls"})

	refs := rgs.FindReferences("MyFunc")
	if len(refs) == 0 {
		t.Error("Failed to find references for MyFunc")
	}
}

func TestRepoGraphDynamicGoModuleDetection(t *testing.T) {
	tempDir := t.TempDir()

	// Create a go.mod with a custom module path
	goMod := "module custom.io/my-project\n\ngo 1.22\n"
	if err := os.WriteFile(filepath.Join(tempDir, "go.mod"), []byte(goMod), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a Go file importing from the custom module
	goContent := `package main

import (
	"fmt"
	"custom.io/my-project/internal/config"
	"github.com/external/dep"
)

func main() {
	fmt.Println("hello")
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "main.go"), []byte(goContent), 0644); err != nil {
		t.Fatal(err)
	}

	rgs := NewRepoGraphService(tempDir)
	graph, err := rgs.Build(context.Background())
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	// Verify module detection
	modulePath := rgs.detectGoModule()
	if modulePath != "custom.io/my-project" {
		t.Errorf("expected module path 'custom.io/my-project', got %q", modulePath)
	}

	// Check that stdlib imports are categorized correctly
	hasStdlib := false
	hasExternal := false
	for _, edge := range graph.Edges {
		if edge.To == "import:std/fmt" {
			hasStdlib = true
		}
		if strings.HasPrefix(edge.To, "import:github/") {
			hasExternal = true
		}
	}
	if !hasStdlib {
		t.Error("expected stdlib import edge for fmt")
	}
	if !hasExternal {
		t.Error("expected external import edge for github.com/external/dep")
	}
}

func TestRepoGraphExternalImportCategorization(t *testing.T) {
	rgs := NewRepoGraphService(t.TempDir())

	tests := []struct {
		importPath string
		expected   string
	}{
		{"github.com/some/repo", "import:github/some/repo"},
		{"gitlab.com/group/project", "import:gitlab/group/project"},
		{"golang.org/x/text", "import:golang-x/text"},
		{"cloud.google.com/go/storage", "import:gcp/go/storage"},
		{"k8s.io/client-go", "import:k8s/client-go"},
		{"gopkg.in/yaml.v3", "import:gopkg/yaml.v3"},
		{"go.uber.org/zap", "import:uber/zap"},
		{"some-unknown.host/pkg", "import:external/some-unknown.host/pkg"},
	}

	for _, tt := range tests {
		result := rgs.categorizeExternalImport(tt.importPath)
		if result != tt.expected {
			t.Errorf("categorizeExternalImport(%q) = %q, want %q", tt.importPath, result, tt.expected)
		}
	}
}

func TestRepoGraphBuildSkipsExcludedDirsInParsePass(t *testing.T) {
	tempDir := t.TempDir()

	rootFile := filepath.Join(tempDir, "main.go")
	rootContent := "package main\nfunc RootSymbol() {}\n"
	if err := os.WriteFile(rootFile, []byte(rootContent), 0644); err != nil {
		t.Fatal(err)
	}

	excludedDir := filepath.Join(tempDir, "node_modules", "dep")
	if err := os.MkdirAll(excludedDir, 0755); err != nil {
		t.Fatal(err)
	}
	excludedFile := filepath.Join(excludedDir, "dep.go")
	excludedContent := "package dep\nfunc ExcludedSymbol() {}\n"
	if err := os.WriteFile(excludedFile, []byte(excludedContent), 0644); err != nil {
		t.Fatal(err)
	}

	runtimeDir := filepath.Join(tempDir, ".hypernexus", "edge-cdp-profile")
	if err := os.MkdirAll(runtimeDir, 0755); err != nil {
		t.Fatal(err)
	}
	runtimeFile := filepath.Join(runtimeDir, "ext.js")
	runtimeContent := "function HiddenSymbol() {}\n"
	if err := os.WriteFile(runtimeFile, []byte(runtimeContent), 0644); err != nil {
		t.Fatal(err)
	}

	rgs := NewRepoGraphService(tempDir)
	if _, err := rgs.Build(context.Background()); err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	if defs := rgs.FindDefinitions("HiddenSymbol"); len(defs) != 0 {
		t.Errorf("expected HiddenSymbol from .hypernexus runtime state to be skipped, got %d definitions", len(defs))
	}
	if defs := rgs.FindDefinitions("RootSymbol"); len(defs) != 1 {
		t.Errorf("expected RootSymbol to be indexed, got %d definitions", len(defs))
	}
	if defs := rgs.FindDefinitions("ExcludedSymbol"); len(defs) != 0 {
		t.Errorf("expected ExcludedSymbol from node_modules to be skipped, got %d definitions", len(defs))
	}
}
func TestRepoGraphBuildIndexesBeyondOldFileCap(t *testing.T) {
	tempDir := t.TempDir()
	for i := 0; i < 600; i++ {
		f := filepath.Join(tempDir, fmt.Sprintf("gen%03d.go", i))
		content := fmt.Sprintf("package gen\nfunc Gen%03d() {}\n", i)
		if err := os.WriteFile(f, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	rgs := NewRepoGraphService(tempDir)
	graph, err := rgs.Build(context.Background())
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if graph.Stats.TotalFiles != 600 {
		t.Errorf("expected 600 files indexed (old cap was 500), got %d", graph.Stats.TotalFiles)
	}
}

func TestRepoGraphSearchRankingAndSummary(t *testing.T) {
	tempDir := t.TempDir()
	src := `package demo
func zzzServerHelper() {}
func handleServerRoute() {}
func Server() {}
func ServerInit() {}
`
	if err := os.WriteFile(filepath.Join(tempDir, "demo.go"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	rgs := NewRepoGraphService(tempDir)
	before := rgs.GetSummary()
	if before.Ready {
		t.Fatalf("expected Ready=false before Build, got %+v", before)
	}

	if _, err := rgs.Build(context.Background()); err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	after := rgs.GetSummary()
	if !after.Ready || after.BuiltAt == nil || after.Stats.TotalFiles != 1 || after.Stats.TotalFunctions != 4 {
		t.Fatalf("unexpected summary after Build: %+v", after)
	}

	// Exact match ("Server") must rank #1 even when limit=1, ahead of prefix
	// ("ServerInit") and substring ("handleServerRoute", "zzzServerHelper").
	top1 := rgs.SearchSymbols("Server", 1)
	if len(top1) != 1 || top1[0].Name != "Server" {
		t.Fatalf("expected exact match 'Server' at rank 1, got %+v", top1)
	}

	top2 := rgs.SearchSymbols("server", 2)
	if len(top2) != 2 || top2[0].Name != "Server" || top2[1].Name != "ServerInit" {
		t.Fatalf("expected ['Server', 'ServerInit'] ranking, got %+v", top2)
	}
}

func TestRepoGraphFindReferencesRealSourceFiles(t *testing.T) {
	tempDir := t.TempDir()
	defSrc := `package demo

func NormalizeQuery(q string) string {
	return q
}
`
	callSrc := `package demo

// NormalizeQuery comment should be ignored
func ExecuteSearch(raw string) string {
	cleaned := NormalizeQuery(raw)
	return cleaned
}
`
	if err := os.WriteFile(filepath.Join(tempDir, "def.go"), []byte(defSrc), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "caller.go"), []byte(callSrc), 0644); err != nil {
		t.Fatal(err)
	}

	rgs := NewRepoGraphService(tempDir)
	if _, err := rgs.Build(context.Background()); err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	refs := rgs.FindReferences("NormalizeQuery")
	if len(refs) != 1 {
		t.Fatalf("expected 1 non-definition, non-comment call-site reference, got %d: %+v", len(refs), refs)
	}
	if refs[0].Path != "caller.go" || refs[0].Name != "ExecuteSearch" || refs[0].LineStart != 5 {
		t.Fatalf("unexpected reference node: %+v", refs[0])
	}
}
