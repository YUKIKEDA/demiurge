package main

import (
	"context"
	"embed"
	"flag"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"demiurge/internal/ai"
	"demiurge/internal/db"
	"demiurge/internal/github"
	"demiurge/internal/runner"
	"demiurge/internal/verify"
)

//go:embed all:web/dist
var webFS embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dbPath := flag.String("db", "demiurge.db", "SQLite database file path")
	pollSec := flag.Int("poll", 120, "GitHub polling interval in seconds")
	flag.Parse()

	store, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("failed to open db: %v", err)
	}
	defer store.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	ghToken := os.Getenv("GITHUB_TOKEN")
	ghClient := github.NewRESTClient(ghToken)
	aiClient := ai.NewDefaultClient()
	if closer, ok := aiClient.(io.Closer); ok {
		defer closer.Close()
	}

	verifier := verify.NewPipeline(store, ghClient, aiClient)
	poller := &github.Poller{
		Store:       store,
		API:         ghClient,
		Interval:    time.Duration(*pollSec) * time.Second,
		Workers:     2,
		OnPRUpdated: verifier.HandlePRUpdated,
	}
	go poller.Start(ctx)

	implRunner := runner.NewHybridRunner(store, ghClient)
	if agentExec, ok := aiClient.(ai.AgentExecutor); ok {
		implRunner.Agent = agentExec
	}

	srvApp := &Server{
		Store:    store,
		AI:       aiClient,
		Grill:    ai.NewGrillEngine(store, aiClient),
		Poller:   poller,
		Verifier: verifier,
		Runner:   implRunner,
		GHToken:  ghToken,
	}

	mux := http.NewServeMux()
	srvApp.RegisterRoutes(mux)

	subFS, _ := fs.Sub(webFS, "web/dist")
	mux.Handle("/", http.FileServer(http.FS(subFS)))

	srv := &http.Server{Addr: *addr, Handler: mux}
	go func() {
		log.Printf("Demiurge listening on http://%s (db=%s, ai=%s)", *addr, *dbPath, aiClient.Name())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down Demiurge...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}
