package server

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerPrompts(server *mcp.Server) {
	server.AddPrompt(&mcp.Prompt{
		Name:        "organize_library",
		Description: "Suggest organization for the document library",
		Arguments: []*mcp.PromptArgument{
			{
				Name:        "strategy",
				Description: "Organization strategy: by-date, by-type, by-project",
				Required:    false,
			},
		},
	}, handleOrganizePrompt)

	server.AddPrompt(&mcp.Prompt{
		Name:        "backup_documents",
		Description: "Create a backup plan for all documents",
		Arguments: []*mcp.PromptArgument{
			{
				Name:        "local_dir",
				Description: "Local backup directory",
				Required:    true,
			},
		},
	}, handleBackupPrompt)

	server.AddPrompt(&mcp.Prompt{
		Name:        "import_documents",
		Description: "Plan batch import from local directory",
		Arguments: []*mcp.PromptArgument{
			{
				Name:        "source_dir",
				Description: "Source directory with PDFs/ePubs",
				Required:    true,
			},
			{
				Name:        "target_folder",
				Description: "Target folder on reMarkable",
				Required:    false,
			},
		},
	}, handleImportPrompt)
}

func handleOrganizePrompt(ctx context.Context, ss *mcp.ServerSession, params *mcp.GetPromptParams) (*mcp.GetPromptResult, error) {
	strategy := "by-project"
	if s, ok := params.Arguments["strategy"]; ok && s != "" {
		strategy = s
	}

	promptText := fmt.Sprintf(`Analyze my reMarkable document library and suggest organization.

Strategy: %s

Steps:
1. Use remarkable_tree to see the current structure
2. Analyze document names and current organization
3. Suggest a new folder structure
4. Provide commands to reorganize (remarkable_mkdir, remarkable_move)

Focus on:
- Grouping related documents
- Creating logical hierarchies
- Reducing clutter in root folder
`, strategy)

	return &mcp.GetPromptResult{
		Messages: []*mcp.PromptMessage{
			{
				Role:    "user",
				Content: &mcp.TextContent{Text: promptText},
			},
		},
	}, nil
}

func handleBackupPrompt(ctx context.Context, ss *mcp.ServerSession, params *mcp.GetPromptParams) (*mcp.GetPromptResult, error) {
	localDir := params.Arguments["local_dir"]
	if localDir == "" {
		localDir = "~/remarkable-backup"
	}

	promptText := fmt.Sprintf(`Create a backup plan for my reMarkable documents.

Backup directory: %s

Steps:
1. Use remarkable_tree to list all documents
2. Create a backup script using remarkable_download
3. Preserve folder structure in local directory
4. List all documents that will be backed up

Output a shell script that can be run to perform the backup.
`, localDir)

	return &mcp.GetPromptResult{
		Messages: []*mcp.PromptMessage{
			{
				Role:    "user",
				Content: &mcp.TextContent{Text: promptText},
			},
		},
	}, nil
}

func handleImportPrompt(ctx context.Context, ss *mcp.ServerSession, params *mcp.GetPromptParams) (*mcp.GetPromptResult, error) {
	sourceDir := params.Arguments["source_dir"]
	if sourceDir == "" {
		sourceDir = "."
	}

	targetFolder := params.Arguments["target_folder"]
	if targetFolder == "" {
		targetFolder = "/Imports"
	}

	promptText := fmt.Sprintf(`Plan a batch import of documents to reMarkable.

Source directory: %s
Target folder: %s

Steps:
1. List PDF and ePub files in source directory
2. Create target folder on reMarkable if needed (remarkable_mkdir)
3. Generate upload commands for each file (remarkable_upload)
4. Verify uploads completed successfully

Provide the sequence of commands to perform the import.
`, sourceDir, targetFolder)

	return &mcp.GetPromptResult{
		Messages: []*mcp.PromptMessage{
			{
				Role:    "user",
				Content: &mcp.TextContent{Text: promptText},
			},
		},
	}, nil
}
