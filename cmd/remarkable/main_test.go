package main

import (
	"os"
	"runtime"
	"testing"
)

func TestCanOpenBrowser(t *testing.T) {
	// Save and restore env vars
	origSSHClient := os.Getenv("SSH_CLIENT")
	origSSHTTY := os.Getenv("SSH_TTY")
	origDisplay := os.Getenv("DISPLAY")
	origWayland := os.Getenv("WAYLAND_DISPLAY")
	defer func() {
		os.Setenv("SSH_CLIENT", origSSHClient)
		os.Setenv("SSH_TTY", origSSHTTY)
		os.Setenv("DISPLAY", origDisplay)
		os.Setenv("WAYLAND_DISPLAY", origWayland)
	}()

	t.Run("returns false in SSH session (SSH_CLIENT)", func(t *testing.T) {
		os.Setenv("SSH_CLIENT", "192.168.1.1 12345 22")
		os.Unsetenv("SSH_TTY")
		if canOpenBrowser() {
			t.Error("expected false when SSH_CLIENT is set")
		}
	})

	t.Run("returns false in SSH session (SSH_TTY)", func(t *testing.T) {
		os.Unsetenv("SSH_CLIENT")
		os.Setenv("SSH_TTY", "/dev/pts/0")
		if canOpenBrowser() {
			t.Error("expected false when SSH_TTY is set")
		}
	})

	t.Run("linux without display returns false", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("linux-specific test")
		}
		os.Unsetenv("SSH_CLIENT")
		os.Unsetenv("SSH_TTY")
		os.Unsetenv("DISPLAY")
		os.Unsetenv("WAYLAND_DISPLAY")
		if canOpenBrowser() {
			t.Error("expected false on Linux without DISPLAY or WAYLAND_DISPLAY")
		}
	})

	t.Run("linux with DISPLAY returns true", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("linux-specific test")
		}
		os.Unsetenv("SSH_CLIENT")
		os.Unsetenv("SSH_TTY")
		os.Setenv("DISPLAY", ":0")
		os.Unsetenv("WAYLAND_DISPLAY")
		if !canOpenBrowser() {
			t.Error("expected true on Linux with DISPLAY set")
		}
	})

	t.Run("linux with WAYLAND_DISPLAY returns true", func(t *testing.T) {
		if runtime.GOOS != "linux" {
			t.Skip("linux-specific test")
		}
		os.Unsetenv("SSH_CLIENT")
		os.Unsetenv("SSH_TTY")
		os.Unsetenv("DISPLAY")
		os.Setenv("WAYLAND_DISPLAY", "wayland-0")
		if !canOpenBrowser() {
			t.Error("expected true on Linux with WAYLAND_DISPLAY set")
		}
	})

	t.Run("macos without SSH returns true", func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("darwin-specific test")
		}
		os.Unsetenv("SSH_CLIENT")
		os.Unsetenv("SSH_TTY")
		if !canOpenBrowser() {
			t.Error("expected true on macOS without SSH")
		}
	})
}

func TestTryOpenBrowser(t *testing.T) {
	// Save and restore env vars
	origSSHClient := os.Getenv("SSH_CLIENT")
	defer os.Setenv("SSH_CLIENT", origSSHClient)

	t.Run("returns false when cannot open browser", func(t *testing.T) {
		os.Setenv("SSH_CLIENT", "192.168.1.1 12345 22")
		if tryOpenBrowser("https://example.com") {
			t.Error("expected false when in SSH session")
		}
	})

	// Note: We can't easily test the success case without actually opening a browser
}
