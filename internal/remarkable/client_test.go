package remarkable

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joshlane/remarkable-mcp/internal/api"
)

func TestDefaultTokenPath(t *testing.T) {
	// Save and restore env vars
	origXDG := os.Getenv("XDG_STATE_HOME")
	defer os.Setenv("XDG_STATE_HOME", origXDG)

	t.Run("uses XDG_STATE_HOME when set", func(t *testing.T) {
		os.Setenv("XDG_STATE_HOME", "/custom/state")
		path := DefaultTokenPath()
		expected := "/custom/state/remarkable-mcp/tokens.json"
		if path != expected {
			t.Errorf("got %q, want %q", path, expected)
		}
	})

	t.Run("falls back to ~/.local/state", func(t *testing.T) {
		os.Unsetenv("XDG_STATE_HOME")
		path := DefaultTokenPath()
		home, _ := os.UserHomeDir()
		expected := filepath.Join(home, ".local", "state", "remarkable-mcp", "tokens.json")
		if path != expected {
			t.Errorf("got %q, want %q", path, expected)
		}
	})
}

func TestTokenStore(t *testing.T) {
	t.Run("IsRegistered", func(t *testing.T) {
		ts := &TokenStore{}
		if ts.IsRegistered() {
			t.Error("empty token store should not be registered")
		}

		ts.DeviceToken = "some-token"
		if !ts.IsRegistered() {
			t.Error("token store with device token should be registered")
		}
	})

	t.Run("HasValidUserToken", func(t *testing.T) {
		ts := &TokenStore{}
		if ts.HasValidUserToken() {
			t.Error("empty token store should not have valid user token")
		}

		ts.UserToken = "some-token"
		ts.UserTokenExpires = time.Now().Add(-1 * time.Hour)
		if ts.HasValidUserToken() {
			t.Error("expired token should not be valid")
		}

		ts.UserTokenExpires = time.Now().Add(1 * time.Hour)
		if !ts.HasValidUserToken() {
			t.Error("future expiry should be valid")
		}
	})
}

func TestLoadSaveTokens(t *testing.T) {
	tmpDir := t.TempDir()
	tokenPath := filepath.Join(tmpDir, "tokens.json")

	t.Run("load nonexistent returns empty", func(t *testing.T) {
		tokens, err := LoadTokens(tokenPath)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tokens.DeviceToken != "" {
			t.Error("expected empty device token")
		}
	})

	t.Run("save and load roundtrip", func(t *testing.T) {
		original := &TokenStore{
			DeviceToken:      "device-token-123",
			DeviceID:         "device-id-456",
			DeviceDesc:       "desktop-linux",
			UserToken:        "user-token-789",
			UserTokenExpires: time.Now().Add(24 * time.Hour).Truncate(time.Second),
			StorageHost:      "https://storage.example.com",
		}

		if err := SaveTokens(tokenPath, original); err != nil {
			t.Fatalf("save failed: %v", err)
		}

		loaded, err := LoadTokens(tokenPath)
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}

		if loaded.DeviceToken != original.DeviceToken {
			t.Errorf("DeviceToken: got %q, want %q", loaded.DeviceToken, original.DeviceToken)
		}
		if loaded.DeviceID != original.DeviceID {
			t.Errorf("DeviceID: got %q, want %q", loaded.DeviceID, original.DeviceID)
		}
		if loaded.UserToken != original.UserToken {
			t.Errorf("UserToken: got %q, want %q", loaded.UserToken, original.UserToken)
		}
		if loaded.StorageHost != original.StorageHost {
			t.Errorf("StorageHost: got %q, want %q", loaded.StorageHost, original.StorageHost)
		}
	})

	t.Run("save creates directory", func(t *testing.T) {
		nestedPath := filepath.Join(tmpDir, "nested", "dir", "tokens.json")
		tokens := &TokenStore{DeviceToken: "test"}
		if err := SaveTokens(nestedPath, tokens); err != nil {
			t.Fatalf("save to nested path failed: %v", err)
		}

		loaded, err := LoadTokens(nestedPath)
		if err != nil {
			t.Fatalf("load from nested path failed: %v", err)
		}
		if loaded.DeviceToken != "test" {
			t.Error("token not saved correctly")
		}
	})
}

func TestBuildPathMap(t *testing.T) {
	// Create mock items
	rootFolderID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	subFolderID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	docID := uuid.MustParse("33333333-3333-3333-3333-333333333333")

	items := []api.DocumentItem{
		{
			ID:           rootFolderID,
			VissibleName: "Projects",
			Type:         api.ItemTypeCollectionType,
			Parent:       api.OptString{},
		},
		{
			ID:           subFolderID,
			VissibleName: "Work",
			Type:         api.ItemTypeCollectionType,
			Parent:       api.NewOptString(rootFolderID.String()),
		},
		{
			ID:           docID,
			VissibleName: "Notes",
			Type:         api.ItemTypeDocumentType,
			Parent:       api.NewOptString(subFolderID.String()),
		},
	}

	client := &Client{tokens: &TokenStore{}}
	pathMap := client.buildPathMap(items)

	tests := []struct {
		id       uuid.UUID
		expected string
	}{
		{rootFolderID, "/Projects"},
		{subFolderID, "/Projects/Work"},
		{docID, "/Projects/Work/Notes"},
	}

	for _, tt := range tests {
		got := pathMap[tt.id.String()]
		if got != tt.expected {
			t.Errorf("path for %s: got %q, want %q", tt.id, got, tt.expected)
		}
	}
}

func TestCountTreeNodes(t *testing.T) {
	doc := &api.DocumentItem{VissibleName: "Doc"}

	tree := &ItemTree{
		Item: &api.DocumentItem{VissibleName: "Root"},
		Children: []*ItemTree{
			{Item: doc, Children: nil},
			{
				Item: &api.DocumentItem{VissibleName: "Folder"},
				Children: []*ItemTree{
					{Item: doc, Children: nil},
					{Item: doc, Children: nil},
				},
			},
		},
	}

	// Root + 2 children + 2 grandchildren = 5
	count := countTreeNodes(tree)
	if count != 5 {
		t.Errorf("got %d, want 5", count)
	}
}

func countTreeNodes(t *ItemTree) int {
	count := 1
	for _, child := range t.Children {
		count += countTreeNodes(child)
	}
	return count
}

