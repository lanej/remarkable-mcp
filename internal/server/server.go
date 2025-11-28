// Package server implements the MCP server for reMarkable.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joshlane/remarkable-mcp/internal/api"
	"github.com/joshlane/remarkable-mcp/internal/remarkable"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Config holds server configuration
type Config struct {
	// MaxResponseTokens is the maximum estimated tokens allowed in a response.
	// Set to 0 for unlimited. Default: 4000 tokens (~16000 chars)
	MaxResponseTokens int
}

// DefaultConfig returns the default server configuration
func DefaultConfig() Config {
	maxTokens := 4000 // ~16000 characters
	if v := os.Getenv("REMARKABLE_MAX_RESPONSE_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxTokens = n
		}
	}
	return Config{
		MaxResponseTokens: maxTokens,
	}
}

var (
	client *remarkable.Client
	config Config
)

func getClient() (*remarkable.Client, error) {
	if client == nil {
		var err error
		client, err = remarkable.NewClient("")
		if err != nil {
			return nil, err
		}
	}
	return client, nil
}

// Run starts the MCP server with the given configuration.
func Run(ctx context.Context, cfg Config) error {
	config = cfg

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "remarkable-mcp",
		Version: "0.1.0",
	}, nil)

	// Register tools
	registerTools(server)

	// Register prompts
	registerPrompts(server)

	// Run with stdio transport
	return server.Run(ctx, mcp.NewStdioTransport())
}

func registerTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_auth_status",
		Description: "Check authentication status and token validity",
	}, handleAuthStatus)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_list",
		Description: "List documents and folders in a path",
	}, handleList)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_search",
		Description: "Search for documents by name (regex supported)",
	}, handleSearch)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_tree",
		Description: "Show document tree structure with optional depth limit and starting path",
	}, handleTree)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_documents",
		Description: "List all documents with pagination and filtering",
	}, handleDocuments)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_folders",
		Description: "List all folders with pagination and filtering",
	}, handleFolders)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_get",
		Description: "Get metadata for a document or folder",
	}, handleGet)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_mkdir",
		Description: "Create a new folder",
	}, handleMkdir)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_move",
		Description: "Move or rename a document/folder",
	}, handleMove)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "remarkable_delete",
		Description: "Delete a document or folder",
	}, handleDelete)
}

// Tool argument structs
type emptyArgs struct{}

type listArgs struct {
	Path      string `json:"path,omitempty" mcp:"description:Folder path (default /)"`
	Recursive bool   `json:"recursive,omitempty" mcp:"description:Include subdirectories"`
	Limit     int    `json:"limit,omitempty" mcp:"description:Maximum items to return (default 50)"`
	Offset    int    `json:"offset,omitempty" mcp:"description:Items to skip for pagination"`
}

type searchArgs struct {
	Query  string `json:"query" mcp:"description:Search query,required"`
	Type   string `json:"type,omitempty" mcp:"description:Filter by type (document or folder)"`
	Limit  int    `json:"limit,omitempty" mcp:"description:Maximum results to return (default 50)"`
	Offset int    `json:"offset,omitempty" mcp:"description:Results to skip for pagination"`
}

type getArgs struct {
	Path string `json:"path" mcp:"description:Document or folder path or ID,required"`
}

type mkdirArgs struct {
	Path string `json:"path" mcp:"description:Full path for new folder,required"`
}

type moveArgs struct {
	Source      string `json:"source" mcp:"description:Source path or ID,required"`
	Destination string `json:"destination" mcp:"description:Destination path,required"`
}

type deleteArgs struct {
	Path      string `json:"path" mcp:"description:Path or ID to delete,required"`
	Permanent bool   `json:"permanent,omitempty" mcp:"description:Permanently delete (skip trash)"`
}

type treeArgs struct {
	Path  string `json:"path,omitempty" mcp:"description:Starting folder path (default root)"`
	Depth int    `json:"depth,omitempty" mcp:"description:Maximum depth (0 = unlimited)"`
}

type documentsArgs struct {
	Parent string `json:"parent,omitempty" mcp:"description:Filter by parent folder path or ID"`
	Limit  int    `json:"limit,omitempty" mcp:"description:Maximum documents to return (default 50)"`
	Offset int    `json:"offset,omitempty" mcp:"description:Documents to skip for pagination"`
}

type foldersArgs struct {
	Parent string `json:"parent,omitempty" mcp:"description:Filter by parent folder path or ID"`
	Limit  int    `json:"limit,omitempty" mcp:"description:Maximum folders to return (default 50)"`
	Offset int    `json:"offset,omitempty" mcp:"description:Folders to skip for pagination"`
}

// Tool handlers

// handleAuthStatus returns detailed authentication status
func handleAuthStatus(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[emptyArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	status := c.GetAuthStatus()

	response := map[string]interface{}{
		"authenticated": status.IsAuthenticated,
		"token_path":    status.TokenPath,
	}

	if status.IsAuthenticated {
		response["device_id"] = status.DeviceID
		response["device_token"] = "present (permanent, never expires)"

		if status.HasValidUserToken {
			response["user_token"] = "valid"
			response["user_token_expires"] = status.UserTokenExpires.Format(time.RFC3339)
			response["user_token_expires_in"] = time.Until(status.UserTokenExpires).Round(time.Minute).String()
		} else {
			response["user_token"] = "expired or missing (will auto-refresh on next API call)"
		}

		if status.StorageHost != "" {
			response["storage_host"] = status.StorageHost
		}
	} else {
		response["message"] = "Not authenticated. Use remarkable_auth_start to begin registration."
	}

	jsonData, _ := json.MarshalIndent(response, "", "  ")
	return textResult(string(jsonData)), nil
}

func handleList(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[listArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	path := params.Arguments.Path
	if path == "" {
		path = "/"
	}

	items, err := c.ListFolder(ctx, path, params.Arguments.Recursive)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	if len(items) == 0 {
		return textResult(fmt.Sprintf("No items in %s", path)), nil
	}

	// Apply pagination
	limit := params.Arguments.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := params.Arguments.Offset
	if offset < 0 {
		offset = 0
	}

	total := len(items)
	if offset >= total {
		return textResult(fmt.Sprintf("No items found (offset %d exceeds total %d)", offset, total)), nil
	}

	end := offset + limit
	if end > total {
		end = total
	}
	paginatedItems := items[offset:end]

	// Build JSON response
	var result []map[string]interface{}
	for _, item := range paginatedItems {
		itemType := "document"
		if item.Type == api.ItemTypeCollectionType {
			itemType = "folder"
		}
		result = append(result, map[string]interface{}{
			"id":     item.ID.String(),
			"name":   item.VissibleName,
			"type":   itemType,
			"parent": item.Parent.Or(""),
		})
	}

	response := map[string]interface{}{
		"path":     path,
		"items":    result,
		"total":    total,
		"offset":   offset,
		"limit":    limit,
		"has_more": end < total,
	}

	jsonData, _ := json.MarshalIndent(response, "", "  ")
	responseText := string(jsonData)

	// Check response size
	if errResult := checkResponseSize(responseText, total, "items"); errResult != nil {
		return errResult, nil
	}

	return textResult(responseText), nil
}

func handleSearch(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[searchArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	items, paths, err := c.Search(ctx, params.Arguments.Query, params.Arguments.Type)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	if len(items) == 0 {
		return textResult("No matching items found."), nil
	}

	// Apply pagination
	limit := params.Arguments.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := params.Arguments.Offset
	if offset < 0 {
		offset = 0
	}

	total := len(items)
	if offset >= total {
		return textResult(fmt.Sprintf("No results found (offset %d exceeds total %d)", offset, total)), nil
	}

	end := offset + limit
	if end > total {
		end = total
	}

	// Build JSON response
	var result []map[string]interface{}
	for i := offset; i < end; i++ {
		item := items[i]
		itemType := "document"
		if item.Type == api.ItemTypeCollectionType {
			itemType = "folder"
		}
		result = append(result, map[string]interface{}{
			"id":   item.ID.String(),
			"name": item.VissibleName,
			"type": itemType,
			"path": paths[i],
		})
	}

	response := map[string]interface{}{
		"query":    params.Arguments.Query,
		"results":  result,
		"total":    total,
		"offset":   offset,
		"limit":    limit,
		"has_more": end < total,
	}

	jsonData, _ := json.MarshalIndent(response, "", "  ")
	responseText := string(jsonData)

	// Check response size
	if errResult := checkResponseSize(responseText, total, "results"); errResult != nil {
		return errResult, nil
	}

	return textResult(responseText), nil
}

func handleTree(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[treeArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	trees, err := c.BuildTree(ctx)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	if len(trees) == 0 {
		return textResult("No documents found."), nil
	}

	// Filter to subtree if path specified
	if params.Arguments.Path != "" && params.Arguments.Path != "/" {
		trees = filterTreeByPath(trees, params.Arguments.Path)
		if len(trees) == 0 {
			return textResult(fmt.Sprintf("No items found at path: %s", params.Arguments.Path)), nil
		}
	}

	var sb strings.Builder
	sb.WriteString("📱 reMarkable\n")
	depth := params.Arguments.Depth
	if depth <= 0 {
		depth = -1 // unlimited
	}

	totalNodes := 0
	for _, tree := range trees {
		totalNodes += countTreeNodes(tree)
	}

	for i, tree := range trees {
		isLast := i == len(trees)-1
		sb.WriteString(treeToASCIIWithDepth(tree, "", isLast, 0, depth))
	}

	responseText := sb.String()

	// Check response size
	if errResult := checkTreeResponseSize(responseText, totalNodes); errResult != nil {
		return errResult, nil
	}

	return textResult(responseText), nil
}

func handleGet(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[getArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	item, err := c.GetItemByPath(ctx, params.Arguments.Path)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	itemType := "document"
	if item.Type == api.ItemTypeCollectionType {
		itemType = "folder"
	}

	parent := item.Parent.Or("(root)")
	if parent == "" {
		parent = "(root)"
	}

	data := map[string]interface{}{
		"id":           item.ID.String(),
		"name":         item.VissibleName,
		"type":         itemType,
		"version":      item.Version,
		"parent":       parent,
		"bookmarked":   item.Bookmarked.Or(false),
		"current_page": item.CurrentPage.Or(0),
	}

	jsonData, _ := json.MarshalIndent(data, "", "  ")
	return textResult(string(jsonData)), nil
}

func handleMkdir(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[mkdirArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	folder, err := c.CreateFolder(ctx, params.Arguments.Path)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	return textResult(fmt.Sprintf("Created folder: %s (ID: %s)", folder.VissibleName, folder.ID)), nil
}

func handleMove(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[moveArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	_, err = c.MoveItem(ctx, params.Arguments.Source, params.Arguments.Destination)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	return textResult(fmt.Sprintf("Moved to: %s", params.Arguments.Destination)), nil
}

func handleDelete(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[deleteArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	if err := c.DeleteItem(ctx, params.Arguments.Path, params.Arguments.Permanent); err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	action := "Moved to trash"
	if params.Arguments.Permanent {
		action = "Permanently deleted"
	}

	return textResult(fmt.Sprintf("%s: %s", action, params.Arguments.Path)), nil
}

func handleDocuments(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[documentsArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	items, err := c.ListItems(ctx)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	// Filter to documents only
	var docs []api.DocumentItem
	for _, item := range items {
		if item.Type == api.ItemTypeDocumentType {
			// Filter by parent if specified
			if params.Arguments.Parent != "" {
				parent := item.Parent.Or("")
				if !matchesParent(ctx, c, parent, params.Arguments.Parent) {
					continue
				}
			}
			docs = append(docs, item)
		}
	}

	// Apply pagination
	limit := params.Arguments.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := params.Arguments.Offset
	if offset < 0 {
		offset = 0
	}

	total := len(docs)
	if offset >= total {
		return textResult(fmt.Sprintf("No documents found (offset %d exceeds total %d)", offset, total)), nil
	}

	end := offset + limit
	if end > total {
		end = total
	}
	docs = docs[offset:end]

	// Build response
	var result []map[string]interface{}
	for _, doc := range docs {
		result = append(result, map[string]interface{}{
			"id":         doc.ID.String(),
			"name":       doc.VissibleName,
			"parent":     doc.Parent.Or(""),
			"bookmarked": doc.Bookmarked.Or(false),
		})
	}

	response := map[string]interface{}{
		"documents": result,
		"total":     total,
		"offset":    offset,
		"limit":     limit,
		"has_more":  end < total,
	}

	jsonData, _ := json.MarshalIndent(response, "", "  ")
	responseText := string(jsonData)

	// Check response size
	if errResult := checkResponseSize(responseText, total, "documents"); errResult != nil {
		return errResult, nil
	}

	return textResult(responseText), nil
}

func handleFolders(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[foldersArgs]) (*mcp.CallToolResultFor[any], error) {
	c, err := getClient()
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	items, err := c.ListItems(ctx)
	if err != nil {
		return textResult(fmt.Sprintf("Error: %v", err)), nil
	}

	// Filter to folders only
	var folders []api.DocumentItem
	for _, item := range items {
		if item.Type == api.ItemTypeCollectionType {
			// Filter by parent if specified
			if params.Arguments.Parent != "" {
				parent := item.Parent.Or("")
				if !matchesParent(ctx, c, parent, params.Arguments.Parent) {
					continue
				}
			}
			folders = append(folders, item)
		}
	}

	// Apply pagination
	limit := params.Arguments.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := params.Arguments.Offset
	if offset < 0 {
		offset = 0
	}

	total := len(folders)
	if offset >= total {
		return textResult(fmt.Sprintf("No folders found (offset %d exceeds total %d)", offset, total)), nil
	}

	end := offset + limit
	if end > total {
		end = total
	}
	folders = folders[offset:end]

	// Build response
	var result []map[string]interface{}
	for _, folder := range folders {
		result = append(result, map[string]interface{}{
			"id":     folder.ID.String(),
			"name":   folder.VissibleName,
			"parent": folder.Parent.Or(""),
		})
	}

	response := map[string]interface{}{
		"folders":  result,
		"total":    total,
		"offset":   offset,
		"limit":    limit,
		"has_more": end < total,
	}

	jsonData, _ := json.MarshalIndent(response, "", "  ")
	responseText := string(jsonData)

	// Check response size
	if errResult := checkResponseSize(responseText, total, "folders"); errResult != nil {
		return errResult, nil
	}

	return textResult(responseText), nil
}

// matchesParent checks if an item's parent matches the specified parent path or ID
func matchesParent(ctx context.Context, c *remarkable.Client, parentID, filterParent string) bool {
	if filterParent == "/" || filterParent == "" {
		return parentID == ""
	}
	// Direct ID match
	if parentID == filterParent {
		return true
	}
	// Try path match
	item, err := c.GetItemByPath(ctx, filterParent)
	if err != nil {
		return false
	}
	return parentID == item.ID.String()
}

// countTreeNodes counts total nodes in a tree
func countTreeNodes(t *remarkable.ItemTree) int {
	count := 1
	for _, child := range t.Children {
		count += countTreeNodes(child)
	}
	return count
}

// filterTreeByPath finds the subtree starting at the given path
func filterTreeByPath(trees []*remarkable.ItemTree, path string) []*remarkable.ItemTree {
	path = strings.TrimPrefix(path, "/")
	parts := strings.Split(path, "/")

	var findInTree func(trees []*remarkable.ItemTree, parts []string) []*remarkable.ItemTree
	findInTree = func(trees []*remarkable.ItemTree, parts []string) []*remarkable.ItemTree {
		if len(parts) == 0 {
			return trees
		}

		target := parts[0]
		for _, tree := range trees {
			if strings.EqualFold(tree.Item.VissibleName, target) {
				if len(parts) == 1 {
					return []*remarkable.ItemTree{tree}
				}
				return findInTree(tree.Children, parts[1:])
			}
		}
		return nil
	}

	return findInTree(trees, parts)
}

// treeToASCIIWithDepth renders tree with depth limit
func treeToASCIIWithDepth(t *remarkable.ItemTree, prefix string, isLast bool, currentDepth, maxDepth int) string {
	if maxDepth > 0 && currentDepth >= maxDepth {
		return ""
	}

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

	// Check if we should show children
	if maxDepth > 0 && currentDepth+1 >= maxDepth {
		if len(t.Children) > 0 {
			result += childPrefix + "└── ... (" + fmt.Sprintf("%d", len(t.Children)) + " items)\n"
		}
		return result
	}

	for i, child := range t.Children {
		isLastChild := i == len(t.Children)-1
		result += treeToASCIIWithDepth(child, childPrefix, isLastChild, currentDepth+1, maxDepth)
	}

	return result
}

// estimateTokens estimates the number of tokens in a string (roughly 4 chars per token)
func estimateTokens(text string) int {
	return (len(text) + 3) / 4
}

// ResponseTooLargeError contains information about an oversized response
type ResponseTooLargeError struct {
	EstimatedTokens int
	MaxTokens       int
	TotalItems      int
	ItemType        string
	Suggestion      string
}

func (e ResponseTooLargeError) Error() string {
	return fmt.Sprintf("Response too large: ~%d tokens (max: %d)", e.EstimatedTokens, e.MaxTokens)
}

// checkResponseSize validates response size and returns an error result if too large
func checkResponseSize(text string, totalItems int, itemType string) *mcp.CallToolResultFor[any] {
	if config.MaxResponseTokens <= 0 {
		return nil // no limit
	}

	tokens := estimateTokens(text)
	if tokens <= config.MaxResponseTokens {
		return nil // within limit
	}

	// Calculate suggested limit to stay within token budget
	suggestedLimit := 1
	if totalItems > 0 && tokens > 0 {
		tokensPerItem := tokens / totalItems
		if tokensPerItem > 0 {
			suggestedLimit = (config.MaxResponseTokens * 80 / 100) / tokensPerItem // 80% of max for safety
			if suggestedLimit < 1 {
				suggestedLimit = 1
			}
		}
	}

	errMsg := fmt.Sprintf(`Response too large: ~%d tokens exceeds limit of %d tokens.

To retrieve this data, use pagination parameters:
  - limit: %d (suggested max items per request)
  - offset: 0, %d, %d, ... (for subsequent pages)

Total %s available: %d
Estimated tokens per item: ~%d

Example: Use limit=%d and increment offset by %d for each page.`,
		tokens, config.MaxResponseTokens,
		suggestedLimit,
		suggestedLimit, suggestedLimit*2,
		itemType, totalItems,
		tokens/max(totalItems, 1),
		suggestedLimit, suggestedLimit)

	return &mcp.CallToolResultFor[any]{
		IsError: true,
		Content: []mcp.Content{
			&mcp.TextContent{Text: errMsg},
		},
	}
}

// checkTreeResponseSize validates tree response size
func checkTreeResponseSize(text string, totalNodes int) *mcp.CallToolResultFor[any] {
	if config.MaxResponseTokens <= 0 {
		return nil
	}

	tokens := estimateTokens(text)
	if tokens <= config.MaxResponseTokens {
		return nil
	}

	errMsg := fmt.Sprintf(`Response too large: ~%d tokens exceeds limit of %d tokens.

To reduce response size, use these parameters:
  - depth: 1 or 2 (limit tree depth)
  - path: "/FolderName" (start from a specific folder)

Total nodes in tree: %d
Current token limit: %d (configurable via REMARKABLE_MAX_RESPONSE_TOKENS env var)

Example: Use depth=2 to show only 2 levels, or path="/Projects" to show a subtree.`,
		tokens, config.MaxResponseTokens,
		totalNodes, config.MaxResponseTokens)

	return &mcp.CallToolResultFor[any]{
		IsError: true,
		Content: []mcp.Content{
			&mcp.TextContent{Text: errMsg},
		},
	}
}

func textResult(text string) *mcp.CallToolResultFor[any] {
	return &mcp.CallToolResultFor[any]{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text},
		},
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
