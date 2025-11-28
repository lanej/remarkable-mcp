package remarkable

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/joshlane/remarkable-mcp/internal/api"
)

const (
	// AuthServerURL is the authentication server.
	// NOTE: my.remarkable.com is now a Vercel frontend; API moved to cloud.remarkable.engineering
	AuthServerURL = "https://webapp-prod.cloud.remarkable.engineering"
	// DiscoveryServerURL is the service discovery server.
	DiscoveryServerURL = "https://service-manager-production-dot-remarkable-production.appspot.com"
	// SyncServerURL is the sync v3 API server for the new sync15 protocol.
	SyncServerURL = "https://internal.cloud.remarkable.com"
)

// TokenStore holds authentication tokens.
type TokenStore struct {
	DeviceToken      string    `json:"device_token,omitempty"`
	DeviceID         string    `json:"device_id,omitempty"`
	DeviceDesc       string    `json:"device_desc,omitempty"`
	UserToken        string    `json:"user_token,omitempty"`
	UserTokenExpires time.Time `json:"user_token_expires,omitempty"`
	StorageHost      string    `json:"storage_host,omitempty"`
}

// DefaultTokenPath returns the default token storage path following XDG Base Directory Specification.
// Uses $XDG_STATE_HOME/remarkable-mcp/tokens.json (default: ~/.local/state/remarkable-mcp/tokens.json)
func DefaultTokenPath() string {
	// Check XDG_STATE_HOME first (for state/runtime data like tokens)
	if xdgState := os.Getenv("XDG_STATE_HOME"); xdgState != "" {
		return filepath.Join(xdgState, "remarkable-mcp", "tokens.json")
	}

	// Fall back to ~/.local/state per XDG spec
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".local", "state", "remarkable-mcp", "tokens.json")
}

// LoadTokens loads tokens from a file.
func LoadTokens(path string) (*TokenStore, error) {
	if path == "" {
		path = DefaultTokenPath()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &TokenStore{}, nil
		}
		return nil, err
	}

	var tokens TokenStore
	if err := json.Unmarshal(data, &tokens); err != nil {
		return nil, err
	}

	return &tokens, nil
}

// SaveTokens saves tokens to a file.
func SaveTokens(path string, tokens *TokenStore) error {
	if path == "" {
		path = DefaultTokenPath()
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(tokens, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

// IsRegistered returns true if a device token is stored.
func (t *TokenStore) IsRegistered() bool {
	return t.DeviceToken != ""
}

// HasValidUserToken returns true if there's a non-expired user token.
func (t *TokenStore) HasValidUserToken() bool {
	if t.UserToken == "" {
		return false
	}
	return time.Now().Before(t.UserTokenExpires)
}

// securitySource implements api.SecuritySource for authentication.
type securitySource struct {
	token string
}

func (s *securitySource) BearerAuth(ctx context.Context, operationName api.OperationName) (api.BearerAuth, error) {
	return api.BearerAuth{Token: s.token}, nil
}

// syncRootResponse is the response from /sync/v3/root
type syncRootResponse struct {
	Hash          string `json:"hash"`
	Generation    int64  `json:"generation"`
	SchemaVersion int    `json:"schemaVersion"`
}

// syncEntry represents an entry in the sync file index
type syncEntry struct {
	Hash       string
	Generation int
	ID         uuid.UUID
	Type       int
	Size       int64
}

// blobMetadata is the metadata stored inside a document blob
type blobMetadata struct {
	VisibleName     string `json:"visibleName"`
	Type            string `json:"type"`
	Parent          string `json:"parent"`
	Version         int    `json:"version"`
	Deleted         bool   `json:"deleted"`
	MetadataModified bool  `json:"metadatamodified"`
	Modified        bool   `json:"modified"`
	Synced          bool   `json:"synced"`
	Pinned          bool   `json:"pinned"`
}

// Client provides access to the reMarkable Cloud API.
type Client struct {
	tokens    *TokenStore
	tokenPath string

	authClient      *api.Client
	discoveryClient *api.Client
	storageClient   *api.Client
	itemsCache      []api.DocumentItem
	httpClient      *http.Client
}

// NewClient creates a new reMarkable client.
func NewClient(tokenPath string) (*Client, error) {
	tokens, err := LoadTokens(tokenPath)
	if err != nil {
		tokens = &TokenStore{}
	}

	// Create auth client (no auth required for registration)
	authClient, err := api.NewClient(AuthServerURL, &securitySource{""})
	if err != nil {
		return nil, fmt.Errorf("create auth client: %w", err)
	}

	// Create discovery client
	discoveryClient, err := api.NewClient(DiscoveryServerURL, &securitySource{tokens.UserToken})
	if err != nil {
		return nil, fmt.Errorf("create discovery client: %w", err)
	}

	return &Client{
		tokens:          tokens,
		tokenPath:       tokenPath,
		authClient:      authClient,
		discoveryClient: discoveryClient,
		httpClient:      &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// Register registers the device with a one-time code.
func (c *Client) Register(ctx context.Context, code string) error {
	// Normalize code to lowercase (API expects lowercase)
	code = strings.ToLower(strings.TrimSpace(code))

	deviceID := uuid.New()

	// Use direct HTTP call for better error handling
	reqBody := map[string]string{
		"code":       code,
		"deviceDesc": "desktop-linux",
		"deviceID":   deviceID.String(),
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	endpoint := AuthServerURL + "/token/json/2/device/new"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(jsonBody))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	// Note: rmapi doesn't set Content-Type, just User-Agent
	httpReq.Header.Set("User-Agent", "remarkable-mcp")

	httpResp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer httpResp.Body.Close()

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if httpResp.StatusCode != http.StatusOK {
		return fmt.Errorf("registration failed (HTTP %d): %s", httpResp.StatusCode, strings.TrimSpace(string(body)))
	}

	c.tokens.DeviceToken = strings.TrimSpace(string(body))
	c.tokens.DeviceID = deviceID.String()
	c.tokens.DeviceDesc = "desktop-linux"

	// Get user token
	if err := c.RefreshUserToken(ctx); err != nil {
		return fmt.Errorf("get user token: %w", err)
	}

	return SaveTokens(c.tokenPath, c.tokens)
}

// RefreshUserToken refreshes the user token.
func (c *Client) RefreshUserToken(ctx context.Context) error {
	if !c.tokens.IsRegistered() {
		return fmt.Errorf("device not registered")
	}

	// Create a client with device token
	client, err := api.NewClient(AuthServerURL, &securitySource{c.tokens.DeviceToken})
	if err != nil {
		return err
	}

	resp, err := client.RefreshUserToken(ctx)
	if err != nil {
		return fmt.Errorf("refresh token: %w", err)
	}

	switch v := resp.(type) {
	case *api.RefreshUserTokenOK:
		token, err := readTextResponse(v)
		if err != nil {
			return err
		}
		c.tokens.UserToken = token
		c.tokens.UserTokenExpires = time.Now().Add(23 * time.Hour)
	default:
		return fmt.Errorf("token refresh failed")
	}

	// Update clients with new token
	c.discoveryClient, _ = api.NewClient(DiscoveryServerURL, &securitySource{c.tokens.UserToken})

	return SaveTokens(c.tokenPath, c.tokens)
}

// EnsureUserToken ensures we have a valid user token.
func (c *Client) EnsureUserToken(ctx context.Context) error {
	if !c.tokens.HasValidUserToken() {
		return c.RefreshUserToken(ctx)
	}
	return nil
}

// getSyncRoot fetches the root hash from the sync v3 API.
func (c *Client) getSyncRoot(ctx context.Context) (*syncRootResponse, error) {
	if err := c.EnsureUserToken(ctx); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, "GET", SyncServerURL+"/sync/v3/root", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.tokens.UserToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sync root failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var root syncRootResponse
	if err := json.NewDecoder(resp.Body).Decode(&root); err != nil {
		return nil, fmt.Errorf("decode sync root: %w", err)
	}

	return &root, nil
}

// getSyncIndex fetches the file index from a hash.
func (c *Client) getSyncIndex(ctx context.Context, hash string) ([]syncEntry, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", SyncServerURL+"/sync/v3/files/"+hash, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.tokens.UserToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sync index failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var entries []syncEntry
	scanner := bufio.NewScanner(resp.Body)

	// Skip schema version line
	if !scanner.Scan() {
		return nil, fmt.Errorf("missing schema version")
	}

	// Skip root info line (generation:parent:count:modifiedTime)
	if !scanner.Scan() {
		return nil, fmt.Errorf("missing root info")
	}

	// Parse entries: hash:generation:uuid:type:size
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ":")
		if len(parts) < 5 {
			continue
		}

		id, err := uuid.Parse(parts[2])
		if err != nil {
			continue
		}

		generation, _ := strconv.Atoi(parts[1])
		itemType, _ := strconv.Atoi(parts[3])
		size, _ := strconv.ParseInt(parts[4], 10, 64)

		entries = append(entries, syncEntry{
			Hash:       parts[0],
			Generation: generation,
			ID:         id,
			Type:       itemType,
			Size:       size,
		})
	}

	return entries, scanner.Err()
}

// getSyncFile fetches a file by hash.
func (c *Client) getSyncFile(ctx context.Context, hash string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", SyncServerURL+"/sync/v3/files/"+hash, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.tokens.UserToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("sync file failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return io.ReadAll(resp.Body)
}

// getDocMetadata fetches just the metadata for a document by parsing its blob index.
// This is much faster than downloading the entire blob.
func (c *Client) getDocMetadata(ctx context.Context, blobHash, docID string) (*blobMetadata, error) {
	// First, get the blob index to find the metadata file hash
	blobData, err := c.getSyncFile(ctx, blobHash)
	if err != nil {
		return nil, fmt.Errorf("get blob index: %w", err)
	}

	// Parse blob index to find metadata file
	// Format: schemaVersion\nrootInfo\nhash:gen:filename:type:size\n...
	metaFileName := docID + ".metadata"
	var metaHash string

	scanner := bufio.NewScanner(bytes.NewReader(blobData))
	// Skip schema version
	scanner.Scan()
	// Skip root info
	scanner.Scan()

	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ":")
		if len(parts) >= 3 && parts[2] == metaFileName {
			metaHash = parts[0]
			break
		}
	}

	if metaHash == "" {
		return nil, fmt.Errorf("metadata file not found in blob index")
	}

	// Fetch the metadata file directly
	metaData, err := c.getSyncFile(ctx, metaHash)
	if err != nil {
		return nil, fmt.Errorf("get metadata file: %w", err)
	}

	var meta blobMetadata
	if err := json.Unmarshal(metaData, &meta); err != nil {
		return nil, fmt.Errorf("decode metadata: %w", err)
	}

	return &meta, nil
}

// getStorageClient returns a storage client, discovering the host if needed.
func (c *Client) getStorageClient(ctx context.Context) (*api.Client, error) {
	if err := c.EnsureUserToken(ctx); err != nil {
		return nil, err
	}

	if c.storageClient != nil && c.tokens.StorageHost != "" {
		return c.storageClient, nil
	}

	// Discover storage host
	params := api.DiscoverStorageServiceParams{
		Environment: api.DiscoverStorageServiceEnvironmentProduction,
		ApiVer:      api.DiscoverStorageServiceApiVer2,
	}

	resp, err := c.discoveryClient.DiscoverStorageService(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("discover storage: %w", err)
	}

	c.tokens.StorageHost = "https://" + resp.Host
	_ = SaveTokens(c.tokenPath, c.tokens)

	c.storageClient, err = api.NewClient(c.tokens.StorageHost, &securitySource{c.tokens.UserToken})
	if err != nil {
		return nil, err
	}

	return c.storageClient, nil
}

// IsAuthenticated returns true if the device is registered.
func (c *Client) IsAuthenticated() bool {
	return c.tokens.IsRegistered()
}

// AuthStatus contains detailed authentication status information.
type AuthStatus struct {
	IsAuthenticated   bool
	DeviceID          string
	HasValidUserToken bool
	UserTokenExpires  time.Time
	StorageHost       string
	TokenPath         string
}

// GetAuthStatus returns detailed authentication status.
func (c *Client) GetAuthStatus() AuthStatus {
	tokenPath := c.tokenPath
	if tokenPath == "" {
		tokenPath = DefaultTokenPath()
	}

	return AuthStatus{
		IsAuthenticated:   c.tokens.IsRegistered(),
		DeviceID:          c.tokens.DeviceID,
		HasValidUserToken: c.tokens.HasValidUserToken(),
		UserTokenExpires:  c.tokens.UserTokenExpires,
		StorageHost:       c.tokens.StorageHost,
		TokenPath:         tokenPath,
	}
}

// ListItems returns all documents and folders using the sync v3 API.
func (c *Client) ListItems(ctx context.Context) ([]api.DocumentItem, error) {
	if c.itemsCache != nil {
		return c.itemsCache, nil
	}

	// Get root hash
	root, err := c.getSyncRoot(ctx)
	if err != nil {
		return nil, fmt.Errorf("get sync root: %w", err)
	}

	// Get file index
	entries, err := c.getSyncIndex(ctx, root.Hash)
	if err != nil {
		return nil, fmt.Errorf("get sync index: %w", err)
	}

	// Convert entries to DocumentItems by fetching metadata
	var items []api.DocumentItem
	for _, entry := range entries {
		// Fetch metadata (only downloads the small .metadata file, not the full blob)
		meta, err := c.getDocMetadata(ctx, entry.Hash, entry.ID.String())
		if err != nil {
			// Skip items without metadata
			continue
		}

		// Skip deleted items
		if meta.Deleted {
			continue
		}

		// Convert metadata type to API type
		var itemType api.ItemType
		if meta.Type == "CollectionType" {
			itemType = api.ItemTypeCollectionType
		} else {
			itemType = api.ItemTypeDocumentType
		}

		item := api.DocumentItem{
			ID:           entry.ID,
			Version:      meta.Version,
			Type:         itemType,
			VissibleName: meta.VisibleName,
		}

		// Set parent if not root
		if meta.Parent != "" && meta.Parent != "trash" {
			item.Parent = api.NewOptString(meta.Parent)
		}

		items = append(items, item)
	}

	c.itemsCache = items
	return items, nil
}

// InvalidateCache clears the items cache.
func (c *Client) InvalidateCache() {
	c.itemsCache = nil
}

// buildPathMap creates a map of item IDs to full paths.
func (c *Client) buildPathMap(items []api.DocumentItem) map[string]string {
	idToItem := make(map[string]api.DocumentItem)
	for _, item := range items {
		idToItem[item.ID.String()] = item
	}

	pathMap := make(map[string]string)
	var getPath func(item api.DocumentItem) string
	getPath = func(item api.DocumentItem) string {
		id := item.ID.String()
		if path, ok := pathMap[id]; ok {
			return path
		}

		parent := item.Parent.Or("")
		var path string
		if parent == "" || parent == "trash" {
			path = "/" + item.VissibleName
		} else if parentItem, ok := idToItem[parent]; ok {
			path = getPath(parentItem) + "/" + item.VissibleName
		} else {
			path = "/" + item.VissibleName
		}

		pathMap[id] = path
		return path
	}

	for _, item := range items {
		getPath(item)
	}

	return pathMap
}

// GetItemByPath returns an item by its path.
func (c *Client) GetItemByPath(ctx context.Context, path string) (*api.DocumentItem, error) {
	items, err := c.ListItems(ctx)
	if err != nil {
		return nil, err
	}

	pathMap := c.buildPathMap(items)

	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	for id, itemPath := range pathMap {
		if itemPath == path {
			for i := range items {
				if items[i].ID.String() == id {
					return &items[i], nil
				}
			}
		}
	}

	return nil, fmt.Errorf("path not found: %s", path)
}

// ListFolder returns items in a folder.
func (c *Client) ListFolder(ctx context.Context, path string, recursive bool) ([]api.DocumentItem, error) {
	items, err := c.ListItems(ctx)
	if err != nil {
		return nil, err
	}

	pathMap := c.buildPathMap(items)

	// Find folder ID
	folderID := ""
	if path != "/" {
		path = strings.TrimSuffix(path, "/")
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}

		found := false
		for _, item := range items {
			if pathMap[item.ID.String()] == path && item.Type == api.ItemTypeCollectionType {
				folderID = item.ID.String()
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("folder not found: %s", path)
		}
	}

	var result []api.DocumentItem
	for _, item := range items {
		parent := item.Parent.Or("")
		if parent == "trash" {
			continue
		}

		if recursive {
			itemPath := pathMap[item.ID.String()]
			targetPath := "/"
			if path != "/" {
				targetPath = path
			}
			if strings.HasPrefix(itemPath, targetPath) && itemPath != targetPath {
				result = append(result, item)
			}
		} else {
			if parent == folderID {
				result = append(result, item)
			}
		}
	}

	return result, nil
}

// Search finds items by name pattern.
func (c *Client) Search(ctx context.Context, query, itemType string) ([]api.DocumentItem, []string, error) {
	items, err := c.ListItems(ctx)
	if err != nil {
		return nil, nil, err
	}

	pathMap := c.buildPathMap(items)
	query = strings.ToLower(query)

	var resultItems []api.DocumentItem
	var resultPaths []string

	for _, item := range items {
		if itemType == "document" && item.Type != api.ItemTypeDocumentType {
			continue
		}
		if itemType == "folder" && item.Type != api.ItemTypeCollectionType {
			continue
		}

		if strings.Contains(strings.ToLower(item.VissibleName), query) {
			resultItems = append(resultItems, item)
			resultPaths = append(resultPaths, pathMap[item.ID.String()])
		}
	}

	return resultItems, resultPaths, nil
}

// CreateFolder creates a new folder.
func (c *Client) CreateFolder(ctx context.Context, path string) (*api.DocumentItem, error) {
	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	parts := strings.Split(path, "/")
	name := parts[len(parts)-1]
	parentPath := strings.Join(parts[:len(parts)-1], "/")
	if parentPath == "" {
		parentPath = "/"
	}

	parentID := ""
	if parentPath != "/" {
		parent, err := c.GetItemByPath(ctx, parentPath)
		if err != nil {
			return nil, fmt.Errorf("parent folder not found: %w", err)
		}
		parentID = parent.ID.String()
	}

	client, err := c.getStorageClient(ctx)
	if err != nil {
		return nil, err
	}

	folderID := uuid.New()

	// Request upload
	uploadReq := []api.UploadRequest{
		{
			ID:      folderID,
			Type:    api.ItemTypeCollectionType,
			Version: 1,
		},
	}

	_, err = client.RequestUpload(ctx, uploadReq)
	if err != nil {
		return nil, fmt.Errorf("request upload: %w", err)
	}

	// Update metadata
	now := time.Now().UTC()
	metaReq := []api.MetadataUpdate{
		{
			ID:             folderID,
			Version:        1,
			Type:           api.NewOptItemType(api.ItemTypeCollectionType),
			VissibleName:   api.NewOptString(name),
			Parent:         api.NewOptString(parentID),
			ModifiedClient: now,
		},
	}

	_, err = client.UpdateMetadata(ctx, metaReq)
	if err != nil {
		return nil, fmt.Errorf("update metadata: %w", err)
	}

	c.InvalidateCache()

	return &api.DocumentItem{
		ID:           folderID,
		Version:      1,
		Type:         api.ItemTypeCollectionType,
		VissibleName: name,
		Parent:       api.NewOptString(parentID),
	}, nil
}

// DeleteItem deletes an item.
func (c *Client) DeleteItem(ctx context.Context, pathOrID string, permanent bool) error {
	var item *api.DocumentItem

	// Try as UUID first
	if id, err := uuid.Parse(pathOrID); err == nil {
		items, err := c.ListItems(ctx)
		if err != nil {
			return err
		}
		for i := range items {
			if items[i].ID == id {
				item = &items[i]
				break
			}
		}
	}

	if item == nil {
		var err error
		item, err = c.GetItemByPath(ctx, pathOrID)
		if err != nil {
			return fmt.Errorf("item not found: %s", pathOrID)
		}
	}

	client, err := c.getStorageClient(ctx)
	if err != nil {
		return err
	}

	if permanent {
		req := []api.DeleteRequest{
			{
				ID:      item.ID,
				Version: item.Version,
			},
		}
		_, err = client.DeleteDocuments(ctx, req)
		if err != nil {
			return fmt.Errorf("delete: %w", err)
		}
	} else {
		// Move to trash
		now := time.Now().UTC()
		metaReq := []api.MetadataUpdate{
			{
				ID:             item.ID,
				Version:        item.Version + 1,
				Parent:         api.NewOptString("trash"),
				ModifiedClient: now,
			},
		}
		_, err = client.UpdateMetadata(ctx, metaReq)
		if err != nil {
			return fmt.Errorf("move to trash: %w", err)
		}
	}

	c.InvalidateCache()
	return nil
}

// MoveItem moves or renames an item.
func (c *Client) MoveItem(ctx context.Context, pathOrID, destination string) (*api.DocumentItem, error) {
	var item *api.DocumentItem

	// Try as UUID first
	if id, err := uuid.Parse(pathOrID); err == nil {
		items, err := c.ListItems(ctx)
		if err != nil {
			return nil, err
		}
		for i := range items {
			if items[i].ID == id {
				item = &items[i]
				break
			}
		}
	}

	if item == nil {
		var err error
		item, err = c.GetItemByPath(ctx, pathOrID)
		if err != nil {
			return nil, fmt.Errorf("item not found: %s", pathOrID)
		}
	}

	newParent := item.Parent.Or("")
	newName := item.VissibleName

	if destination == "trash" {
		newParent = "trash"
	} else if strings.Contains(destination, "/") {
		parts := strings.Split(strings.TrimSuffix(destination, "/"), "/")
		newName = parts[len(parts)-1]
		parentPath := strings.Join(parts[:len(parts)-1], "/")
		if parentPath == "" {
			parentPath = "/"
		}
		if parentPath != "/" {
			parent, err := c.GetItemByPath(ctx, parentPath)
			if err != nil {
				return nil, fmt.Errorf("destination folder not found: %w", err)
			}
			newParent = parent.ID.String()
		} else {
			newParent = ""
		}
	} else {
		newParent = destination
	}

	client, err := c.getStorageClient(ctx)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	metaReq := []api.MetadataUpdate{
		{
			ID:             item.ID,
			Version:        item.Version + 1,
			Type:           api.NewOptItemType(item.Type),
			VissibleName:   api.NewOptString(newName),
			Parent:         api.NewOptString(newParent),
			ModifiedClient: now,
		},
	}

	_, err = client.UpdateMetadata(ctx, metaReq)
	if err != nil {
		return nil, fmt.Errorf("update metadata: %w", err)
	}

	c.InvalidateCache()

	return &api.DocumentItem{
		ID:           item.ID,
		Version:      item.Version + 1,
		Type:         item.Type,
		VissibleName: newName,
		Parent:       api.NewOptString(newParent),
	}, nil
}

// ItemTree represents a hierarchical tree of items.
type ItemTree struct {
	Item     *api.DocumentItem
	Children []*ItemTree
}

// ToASCII renders the tree as ASCII art.
func (t *ItemTree) ToASCII(prefix string, isLast bool) string {
	connector := "├── "
	if isLast {
		connector = "└── "
	}

	icon := "📄"
	if t.Item.Type == api.ItemTypeCollectionType {
		icon = "📁"
	}

	result := prefix + connector + icon + " " + t.Item.VissibleName + "\n"

	childPrefix := prefix
	if isLast {
		childPrefix += "    "
	} else {
		childPrefix += "│   "
	}

	for i, child := range t.Children {
		isLastChild := i == len(t.Children)-1
		result += child.ToASCII(childPrefix, isLastChild)
	}

	return result
}

// BuildTree builds a hierarchical tree of items.
func (c *Client) BuildTree(ctx context.Context) ([]*ItemTree, error) {
	items, err := c.ListItems(ctx)
	if err != nil {
		return nil, err
	}

	idToTree := make(map[string]*ItemTree)

	// Create tree nodes
	for i := range items {
		item := &items[i]
		parent := item.Parent.Or("")
		if parent == "trash" {
			continue
		}
		idToTree[item.ID.String()] = &ItemTree{Item: item}
	}

	// Build hierarchy
	var roots []*ItemTree
	for i := range items {
		item := &items[i]
		parent := item.Parent.Or("")
		if parent == "trash" {
			continue
		}

		tree := idToTree[item.ID.String()]
		if parent == "" {
			roots = append(roots, tree)
		} else if parentTree, ok := idToTree[parent]; ok {
			parentTree.Children = append(parentTree.Children, tree)
		}
	}

	// Sort
	var sortTree func(t *ItemTree)
	sortTree = func(t *ItemTree) {
		sort.Slice(t.Children, func(i, j int) bool {
			return strings.ToLower(t.Children[i].Item.VissibleName) < strings.ToLower(t.Children[j].Item.VissibleName)
		})
		for _, child := range t.Children {
			sortTree(child)
		}
	}

	sort.Slice(roots, func(i, j int) bool {
		return strings.ToLower(roots[i].Item.VissibleName) < strings.ToLower(roots[j].Item.VissibleName)
	})
	for _, root := range roots {
		sortTree(root)
	}

	return roots, nil
}

// readTextResponse reads a text/plain response body from an io.Reader.
func readTextResponse(r io.Reader) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// Helper for WithServerURL
func withStorageURL(ctx context.Context, host string) context.Context {
	u, _ := url.Parse(host)
	return api.WithServerURL(ctx, u)
}
