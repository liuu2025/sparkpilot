package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sparkpilot/server/internal/host"
	"sparkpilot/server/internal/modules/identity"
	"sparkpilot/server/internal/worker/automationworker"
	"syscall"
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == "automation-worker" && os.Args[2] == "--request" {
		if err := automationworker.Run(os.Args[3]); err != nil {
			log.Printf("automation worker: %v", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "admin" {
		if err := identity.RunAdminCLI(os.Args[2:], os.Stdout); err != nil {
			log.Printf("administrator command: %v", err)
			os.Exit(1)
		}
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := host.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
