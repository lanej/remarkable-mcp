//go:build acceptance

package remarkable

import (
	"context"
	"testing"
	"time"
)

// These tests require authentication and run against the real reMarkable API.
// Run with: go test -tags=acceptance ./internal/remarkable/...
//
// Skip write operations (mkdir, move, delete) to avoid modifying user data.

func getAuthenticatedClient(t *testing.T) *Client {
	t.Helper()

	client, err := NewClient("")
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}

	if !client.IsAuthenticated() {
		t.Skip("not authenticated - run 'remarkable-mcp auth' first")
	}

	return client
}

func TestAcceptance_AuthStatus(t *testing.T) {
	client := getAuthenticatedClient(t)

	status := client.GetAuthStatus()

	if !status.IsAuthenticated {
		t.Error("expected IsAuthenticated=true")
	}
	if status.DeviceID == "" {
		t.Error("expected non-empty DeviceID")
	}
	if status.TokenPath == "" {
		t.Error("expected non-empty TokenPath")
	}

	t.Logf("Device ID: %s", status.DeviceID)
	t.Logf("Token Path: %s", status.TokenPath)
	t.Logf("Has Valid User Token: %v", status.HasValidUserToken)
	if status.HasValidUserToken {
		t.Logf("User Token Expires: %s", status.UserTokenExpires.Format(time.RFC3339))
	}
}

func TestAcceptance_ListItems(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	items, err := client.ListItems(ctx)
	if err != nil {
		t.Fatalf("ListItems failed: %v", err)
	}

	t.Logf("Found %d items", len(items))

	// Count documents vs folders
	var docs, folders int
	for _, item := range items {
		if item.Type == "DocumentType" {
			docs++
		} else {
			folders++
		}
	}
	t.Logf("Documents: %d, Folders: %d", docs, folders)
}

func TestAcceptance_ListFolder_Root(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	items, err := client.ListFolder(ctx, "/", false)
	if err != nil {
		t.Fatalf("ListFolder failed: %v", err)
	}

	t.Logf("Found %d items in root", len(items))

	for _, item := range items {
		t.Logf("  - %s (%s)", item.VissibleName, item.Type)
	}
}

func TestAcceptance_ListFolder_Recursive(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	items, err := client.ListFolder(ctx, "/", true)
	if err != nil {
		t.Fatalf("ListFolder recursive failed: %v", err)
	}

	t.Logf("Found %d items total (recursive)", len(items))
}

func TestAcceptance_Search(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Search for a common term that's likely to exist
	items, paths, err := client.Search(ctx, "a", "")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	t.Logf("Found %d items matching 'a'", len(items))
	for i, item := range items {
		if i >= 5 {
			t.Logf("  ... and %d more", len(items)-5)
			break
		}
		t.Logf("  - %s (%s)", paths[i], item.Type)
	}
}

func TestAcceptance_Search_Documents(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	items, _, err := client.Search(ctx, "", "document")
	if err != nil {
		t.Fatalf("Search documents failed: %v", err)
	}

	t.Logf("Found %d documents", len(items))
}

func TestAcceptance_Search_Folders(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	items, _, err := client.Search(ctx, "", "folder")
	if err != nil {
		t.Fatalf("Search folders failed: %v", err)
	}

	t.Logf("Found %d folders", len(items))
}

func TestAcceptance_BuildTree(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	trees, err := client.BuildTree(ctx)
	if err != nil {
		t.Fatalf("BuildTree failed: %v", err)
	}

	t.Logf("Found %d root items", len(trees))

	// Count total nodes
	var countNodes func([]*ItemTree) int
	countNodes = func(trees []*ItemTree) int {
		count := 0
		for _, tree := range trees {
			count++
			count += countNodes(tree.Children)
		}
		return count
	}

	total := countNodes(trees)
	t.Logf("Total nodes in tree: %d", total)

	// Show first few root items
	for i, tree := range trees {
		if i >= 5 {
			t.Logf("  ... and %d more root items", len(trees)-5)
			break
		}
		childCount := len(tree.Children)
		t.Logf("  - %s (%s) [%d children]", tree.Item.VissibleName, tree.Item.Type, childCount)
	}
}

func TestAcceptance_GetItemByPath(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// First, get a known item from the root
	items, err := client.ListFolder(ctx, "/", false)
	if err != nil {
		t.Fatalf("ListFolder failed: %v", err)
	}

	if len(items) == 0 {
		t.Skip("no items in root folder")
	}

	// Get the first item by path
	targetName := items[0].VissibleName
	targetPath := "/" + targetName

	item, err := client.GetItemByPath(ctx, targetPath)
	if err != nil {
		t.Fatalf("GetItemByPath(%q) failed: %v", targetPath, err)
	}

	if item.VissibleName != targetName {
		t.Errorf("got name %q, want %q", item.VissibleName, targetName)
	}

	t.Logf("Successfully retrieved: %s (ID: %s)", item.VissibleName, item.ID)
}

func TestAcceptance_GetItemByPath_NotFound(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := client.GetItemByPath(ctx, "/NonExistentPath12345")
	if err == nil {
		t.Error("expected error for non-existent path")
	}
}

func TestAcceptance_EnsureUserToken(t *testing.T) {
	client := getAuthenticatedClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	err := client.EnsureUserToken(ctx)
	if err != nil {
		t.Fatalf("EnsureUserToken failed: %v", err)
	}

	status := client.GetAuthStatus()
	if !status.HasValidUserToken {
		t.Error("expected valid user token after EnsureUserToken")
	}

	t.Logf("User token valid until: %s", status.UserTokenExpires.Format(time.RFC3339))
}

func TestAcceptance_CacheInvalidation(t *testing.T) {
	client := getAuthenticatedClient(t)

	// Use separate contexts for each call since sync v3 can take ~30s per full fetch
	ctx1, cancel1 := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel1()

	// First call should populate cache
	items1, err := client.ListItems(ctx1)
	if err != nil {
		t.Fatalf("first ListItems failed: %v", err)
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel2()

	// Second call should use cache (fast)
	items2, err := client.ListItems(ctx2)
	if err != nil {
		t.Fatalf("second ListItems failed: %v", err)
	}

	if len(items1) != len(items2) {
		t.Errorf("cached result differs: got %d, want %d", len(items2), len(items1))
	}

	// Invalidate cache
	client.InvalidateCache()

	ctx3, cancel3 := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel3()

	// Third call should fetch fresh data
	items3, err := client.ListItems(ctx3)
	if err != nil {
		t.Fatalf("third ListItems failed: %v", err)
	}

	t.Logf("Items: %d (fresh) -> %d (cached) -> %d (after invalidation)", len(items1), len(items2), len(items3))
}
