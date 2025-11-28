package server

import (
	"testing"

	"github.com/joshlane/remarkable-mcp/internal/api"
	"github.com/joshlane/remarkable-mcp/internal/remarkable"
)

func TestEstimateTokens(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{"", 0},
		{"a", 1},
		{"ab", 1},
		{"abc", 1},
		{"abcd", 1},
		{"abcde", 2},
		{"12345678", 2},
		{"hello world!", 3}, // 12 chars = 3 tokens
	}

	for _, tt := range tests {
		got := estimateTokens(tt.input)
		if got != tt.expected {
			t.Errorf("estimateTokens(%q) = %d, want %d", tt.input, got, tt.expected)
		}
	}
}

func TestCheckResponseSize(t *testing.T) {
	// Save original config
	origConfig := config
	defer func() { config = origConfig }()

	t.Run("no limit returns nil", func(t *testing.T) {
		config = Config{MaxResponseTokens: 0}
		result := checkResponseSize("any text here", 10, "items")
		if result != nil {
			t.Error("expected nil when no limit set")
		}
	})

	t.Run("within limit returns nil", func(t *testing.T) {
		config = Config{MaxResponseTokens: 100}
		result := checkResponseSize("short text", 5, "items")
		if result != nil {
			t.Error("expected nil when within limit")
		}
	})

	t.Run("exceeds limit returns error", func(t *testing.T) {
		config = Config{MaxResponseTokens: 10}
		// Create text that exceeds 10 tokens (40+ chars)
		longText := "this is a very long text that exceeds the token limit we set"
		result := checkResponseSize(longText, 5, "items")
		if result == nil {
			t.Error("expected error result when exceeding limit")
		}
		if !result.IsError {
			t.Error("result should have IsError=true")
		}
	})
}

func TestCheckTreeResponseSize(t *testing.T) {
	origConfig := config
	defer func() { config = origConfig }()

	t.Run("no limit returns nil", func(t *testing.T) {
		config = Config{MaxResponseTokens: 0}
		result := checkTreeResponseSize("any text", 100)
		if result != nil {
			t.Error("expected nil when no limit set")
		}
	})

	t.Run("within limit returns nil", func(t *testing.T) {
		config = Config{MaxResponseTokens: 100}
		result := checkTreeResponseSize("short", 5)
		if result != nil {
			t.Error("expected nil when within limit")
		}
	})
}

func TestCountTreeNodes(t *testing.T) {
	doc := &api.DocumentItem{VissibleName: "Doc"}
	folder := &api.DocumentItem{VissibleName: "Folder"}

	tests := []struct {
		name     string
		tree     *remarkable.ItemTree
		expected int
	}{
		{
			name:     "single node",
			tree:     &remarkable.ItemTree{Item: doc},
			expected: 1,
		},
		{
			name: "parent with two children",
			tree: &remarkable.ItemTree{
				Item: folder,
				Children: []*remarkable.ItemTree{
					{Item: doc},
					{Item: doc},
				},
			},
			expected: 3,
		},
		{
			name: "nested structure",
			tree: &remarkable.ItemTree{
				Item: folder,
				Children: []*remarkable.ItemTree{
					{
						Item: folder,
						Children: []*remarkable.ItemTree{
							{Item: doc},
						},
					},
				},
			},
			expected: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := countTreeNodes(tt.tree)
			if got != tt.expected {
				t.Errorf("got %d, want %d", got, tt.expected)
			}
		})
	}
}

func TestFilterTreeByPath(t *testing.T) {
	rootFolder := &api.DocumentItem{VissibleName: "Projects", Type: api.ItemTypeCollectionType}
	subFolder := &api.DocumentItem{VissibleName: "Work", Type: api.ItemTypeCollectionType}
	doc := &api.DocumentItem{VissibleName: "Notes", Type: api.ItemTypeDocumentType}

	trees := []*remarkable.ItemTree{
		{
			Item: rootFolder,
			Children: []*remarkable.ItemTree{
				{
					Item: subFolder,
					Children: []*remarkable.ItemTree{
						{Item: doc},
					},
				},
			},
		},
	}

	t.Run("find root folder", func(t *testing.T) {
		result := filterTreeByPath(trees, "/Projects")
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
		if result[0].Item.VissibleName != "Projects" {
			t.Errorf("got %q, want %q", result[0].Item.VissibleName, "Projects")
		}
	})

	t.Run("find nested folder", func(t *testing.T) {
		result := filterTreeByPath(trees, "/Projects/Work")
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
		if result[0].Item.VissibleName != "Work" {
			t.Errorf("got %q, want %q", result[0].Item.VissibleName, "Work")
		}
	})

	t.Run("find document", func(t *testing.T) {
		result := filterTreeByPath(trees, "/Projects/Work/Notes")
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
		if result[0].Item.VissibleName != "Notes" {
			t.Errorf("got %q, want %q", result[0].Item.VissibleName, "Notes")
		}
	})

	t.Run("not found returns nil", func(t *testing.T) {
		result := filterTreeByPath(trees, "/NonExistent")
		if result != nil {
			t.Errorf("expected nil, got %v", result)
		}
	})

	t.Run("handles path without leading slash", func(t *testing.T) {
		result := filterTreeByPath(trees, "Projects")
		if len(result) != 1 {
			t.Fatalf("expected 1 result, got %d", len(result))
		}
	})
}

func TestTreeToASCIIWithDepth(t *testing.T) {
	folder := &api.DocumentItem{VissibleName: "Folder", Type: api.ItemTypeCollectionType}
	doc := &api.DocumentItem{VissibleName: "Doc", Type: api.ItemTypeDocumentType}

	tree := &remarkable.ItemTree{
		Item: folder,
		Children: []*remarkable.ItemTree{
			{Item: doc},
		},
	}

	t.Run("renders basic tree", func(t *testing.T) {
		result := treeToASCIIWithDepth(tree, "", true, 0, -1)
		if result == "" {
			t.Error("expected non-empty output")
		}
		// Should contain folder and doc names
		if !contains(result, "Folder") {
			t.Error("output should contain 'Folder'")
		}
		if !contains(result, "Doc") {
			t.Error("output should contain 'Doc'")
		}
	})

	t.Run("respects depth limit", func(t *testing.T) {
		result := treeToASCIIWithDepth(tree, "", true, 0, 1)
		// At depth 1, should show folder but children should be summarized
		if !contains(result, "Folder") {
			t.Error("output should contain 'Folder'")
		}
		if !contains(result, "1 items") {
			t.Error("output should show item count for truncated children")
		}
	})

	t.Run("depth 0 returns empty", func(t *testing.T) {
		result := treeToASCIIWithDepth(tree, "", true, 1, 1)
		if result != "" {
			t.Errorf("expected empty at depth limit, got %q", result)
		}
	})
}

func TestMax(t *testing.T) {
	tests := []struct {
		a, b, expected int
	}{
		{1, 2, 2},
		{2, 1, 2},
		{0, 0, 0},
		{-1, 1, 1},
		{100, 50, 100},
	}

	for _, tt := range tests {
		got := max(tt.a, tt.b)
		if got != tt.expected {
			t.Errorf("max(%d, %d) = %d, want %d", tt.a, tt.b, got, tt.expected)
		}
	}
}

func TestTextResult(t *testing.T) {
	result := textResult("hello world")
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.IsError {
		t.Error("expected IsError=false")
	}
	if len(result.Content) != 1 {
		t.Fatalf("expected 1 content item, got %d", len(result.Content))
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
