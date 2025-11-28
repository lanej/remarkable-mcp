// remarkable-mcp is an MCP server for the reMarkable tablet cloud API.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/joshlane/remarkable-mcp/internal/remarkable"
	"github.com/joshlane/remarkable-mcp/internal/server"
)

func main() {
	if len(os.Args) < 2 {
		// Default: run MCP server (for MCP client compatibility)
		runServe(os.Args[1:])
		return
	}

	switch os.Args[1] {
	case "auth":
		runAuth(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	case "help", "-h", "--help":
		printUsage()
	case "version", "-v", "--version":
		fmt.Println("remarkable-mcp v0.1.0")
	default:
		// Check if it's a flag for serve command
		if strings.HasPrefix(os.Args[1], "-") {
			runServe(os.Args[1:])
		} else {
			fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", os.Args[1])
			printUsage()
			os.Exit(1)
		}
	}
}

func printUsage() {
	fmt.Print(`remarkable-mcp - MCP server for reMarkable tablet cloud API

Usage:
  remarkable-mcp [command] [options]

Commands:
  auth           Authenticate with reMarkable cloud (interactive)
  auth status    Check authentication status
  auth revoke    Remove stored authentication tokens
  serve          Run the MCP server (default if no command given)
  help           Show this help message
  version        Show version

Examples:
  remarkable-mcp auth              # First-time setup
  remarkable-mcp auth status       # Check if authenticated
  remarkable-mcp serve             # Run MCP server
  remarkable-mcp                   # Run MCP server (default)

Options (for serve):
  -max-response-tokens int    Maximum tokens per response (default: 4000, env: REMARKABLE_MAX_RESPONSE_TOKENS)
`)
}

func runAuth(args []string) {
	if len(args) > 0 {
		switch args[0] {
		case "status":
			authStatus()
		case "revoke":
			authRevoke()
		default:
			fmt.Fprintf(os.Stderr, "Unknown auth subcommand: %s\n", args[0])
			os.Exit(1)
		}
		return
	}

	// Interactive auth flow
	authInteractive()
}

// canOpenBrowser checks if we're in an environment where opening a browser makes sense
func canOpenBrowser() bool {
	// Skip if in SSH session
	if os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != "" {
		return false
	}
	// On Linux, check for DISPLAY or WAYLAND_DISPLAY
	if runtime.GOOS == "linux" {
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false
		}
	}
	return true
}

// tryOpenBrowser attempts to open the URL in the default browser
func tryOpenBrowser(url string) bool {
	if !canOpenBrowser() {
		return false
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		return false
	}

	// Run in background, don't wait or check errors
	if err := cmd.Start(); err != nil {
		return false
	}
	return true
}

func authInteractive() {
	client, err := remarkable.NewClient("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if client.IsAuthenticated() {
		status := client.GetAuthStatus()
		fmt.Println("Already authenticated!")
		fmt.Printf("  Device ID: %s\n", status.DeviceID)
		fmt.Printf("  Token file: %s\n", status.TokenPath)
		fmt.Println("\nUse 'remarkable-mcp auth revoke' to remove credentials and re-authenticate.")
		return
	}

	authURL := "https://my.remarkable.com/device/desktop/connect"

	fmt.Println("reMarkable Cloud Authentication")
	fmt.Println("================================")
	fmt.Println()

	if tryOpenBrowser(authURL) {
		fmt.Println("Opening browser to get authentication code...")
		fmt.Println()
		fmt.Printf("  %s\n", authURL)
	} else {
		fmt.Println("Open this URL in your browser:")
		fmt.Println()
		fmt.Printf("  %s\n", authURL)
	}
	fmt.Println()
	fmt.Println("Log in to your reMarkable account and copy the 8-character code.")
	fmt.Println()

	reader := bufio.NewReader(os.Stdin)
	fmt.Print("Enter code: ")
	code, err := reader.ReadString('\n')
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading input: %v\n", err)
		os.Exit(1)
	}
	code = strings.TrimSpace(code)

	if len(code) != 8 {
		fmt.Fprintf(os.Stderr, "Error: Code must be 8 characters (got %d)\n", len(code))
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fmt.Println("\nRegistering device...")
	if err := client.Register(ctx, code); err != nil {
		fmt.Fprintf(os.Stderr, "Registration failed: %v\n", err)
		os.Exit(1)
	}

	status := client.GetAuthStatus()
	fmt.Println("\nSuccess! Device registered.")
	fmt.Printf("  Device ID: %s\n", status.DeviceID)
	fmt.Printf("  Token file: %s\n", status.TokenPath)
	fmt.Println("\nYou can now run 'remarkable-mcp serve' or use with an MCP client.")
}

func authStatus() {
	client, err := remarkable.NewClient("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	status := client.GetAuthStatus()
	fmt.Printf("Token file: %s\n", status.TokenPath)
	fmt.Println()

	if !status.IsAuthenticated {
		fmt.Println("Status: Not authenticated")
		fmt.Println("\nRun 'remarkable-mcp auth' to authenticate.")
		os.Exit(1)
	}

	fmt.Println("Status: Authenticated")
	fmt.Printf("Device ID: %s\n", status.DeviceID)
	fmt.Println("Device token: present (permanent)")

	if status.HasValidUserToken {
		fmt.Printf("User token: valid (expires %s)\n", status.UserTokenExpires.Format(time.RFC3339))
		fmt.Printf("Expires in: %s\n", time.Until(status.UserTokenExpires).Round(time.Minute))
	} else {
		fmt.Println("User token: expired (will auto-refresh on next API call)")
	}

	if status.StorageHost != "" {
		fmt.Printf("Storage host: %s\n", status.StorageHost)
	}
}

func authRevoke() {
	tokenPath := remarkable.DefaultTokenPath()

	if _, err := os.Stat(tokenPath); os.IsNotExist(err) {
		fmt.Println("No tokens found. Already logged out.")
		return
	}

	if err := os.Remove(tokenPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error removing token file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Removed: %s\n", tokenPath)
	fmt.Println("Successfully logged out.")
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	maxTokens := fs.Int("max-response-tokens", 0, "Maximum tokens per response (0 = use env var or default 4000)")
	fs.Parse(args)

	// Check authentication before starting server
	client, err := remarkable.NewClient("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if !client.IsAuthenticated() {
		fmt.Fprintln(os.Stderr, "Error: Not authenticated with reMarkable cloud.")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Run 'remarkable-mcp auth' to authenticate first.")
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cfg := server.DefaultConfig()
	if *maxTokens > 0 {
		cfg.MaxResponseTokens = *maxTokens
	}

	if err := server.Run(ctx, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
