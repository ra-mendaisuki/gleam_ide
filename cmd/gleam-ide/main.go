package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"gleam-ide/internal/server"
)

func main() {
	portFlag := flag.Int("port", 0, "Local loopback TCP port (0 = automatic private ephemeral port for desktop app)")
	wsFlag := flag.String("workspace", "", "Path to Gleam project directory (defaults to ./demo_project)")
	noWindowFlag := flag.Bool("no-window", false, "Run headless backend server without opening the native desktop GUI window")
	hostFlag := flag.String("host", "127.0.0.1", "Loopback interface to bind")
	flag.Parse()

	workspaceDir := *wsFlag
	if workspaceDir == "" {
		exePath, err := os.Executable()
		baseDir := ""
		if err == nil {
			baseDir = filepath.Dir(exePath)
		}
		cwd, err := os.Getwd()
		if err != nil {
			cwd = baseDir
		}
		if _, err := os.Stat(filepath.Join(cwd, "gleam.toml")); err == nil {
			workspaceDir = cwd
		} else if baseDir != "" {
			if _, err := os.Stat(filepath.Join(baseDir, "demo_project")); err == nil {
				workspaceDir = filepath.Join(baseDir, "demo_project")
			} else {
				workspaceDir = filepath.Join(cwd, "demo_project")
			}
		} else {
			workspaceDir = filepath.Join(cwd, "demo_project")
		}
	}

	ideServer, err := server.NewIDEServer(workspaceDir)
	if err != nil {
		log.Fatalf("Failed to initialize Gleam Studio IDE: %v", err)
	}

	// Headless / Automated Test Server Mode
	if *noWindowFlag {
		port := *portFlag
		if port == 0 {
			port = 8420
		}
		ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", *hostFlag, port))
		if err != nil {
			ln, err = net.Listen("tcp", fmt.Sprintf("%s:0", *hostFlag))
			if err != nil {
				log.Fatalf("Failed to bind TCP listener: %v", err)
			}
		}
		fmt.Printf("Gleam Studio IDE headless server listening on http://%s\n", ln.Addr().String())
		if err := http.Serve(ln, ideServer); err != nil {
			log.Fatalf("IDE server terminated: %v", err)
		}
		return
	}

	// Native Windows Desktop GUI Application Mode (like VS Code!)
	attachDesktopHooks(ideServer)

	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", *hostFlag, *portFlag))
	if err != nil {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatalf("Failed to bind internal loopback IPC listener: %v", err)
		}
	}

	httpSrv := &http.Server{Handler: ideServer}
	go func() {
		_ = httpSrv.Serve(ln)
	}()

	localURL := "http://" + ln.Addr().String()
	initialTitle := fmt.Sprintf("%s — Gleam Studio IDE", filepath.Base(workspaceDir))

	if err := runNativeDesktopApp(localURL, initialTitle); err != nil {
		// Keep server running only if non-Windows fallback opened external viewer
		select {}
	}

	// Cleanly shut down in-process engine as soon as the desktop window closes
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}
