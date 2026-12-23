// Command shogello-server runs the Shogello match server.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"shogello/server"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data-dir", "./data", "directory for kifu files and results.jsonl")
	stones := flag.Int("stones", 10, "stones in hand per player")
	moveLimit := flag.Int("move-limit", 100, "moves per game")
	moveTimeout := flag.Duration("move-timeout", 10*time.Second, "time to answer a turn")
	helloTimeout := flag.Duration("hello-timeout", 10*time.Second, "time from connecting to hello")
	idleTimeout := flag.Duration("idle-timeout", time.Hour, "time in the queue, or silent outside a game")
	maxConns := flag.Int("max-conns", 100, "simultaneous connections")
	flag.Parse()
	// A kifu with negative stones could not be read back, and server.New would
	// silently replace a move limit below 1 with the default.
	if *stones < 0 {
		slog.Error("--stones must be 0 or more", "stones", *stones)
		os.Exit(2)
	}
	if *moveLimit < 1 {
		slog.Error("--move-limit must be 1 or more", "move-limit", *moveLimit)
		os.Exit(2)
	}
	if *helloTimeout <= 0 {
		*helloTimeout = 10 * time.Second // http.Server would read 0 as "no timeout"
	}

	srv := server.New(server.Config{
		DataDir: *dataDir, Stones: *stones, MoveLimit: *moveLimit, MoveTimeout: *moveTimeout,
		HelloTimeout: *helloTimeout, IdleTimeout: *idleTimeout, MaxConns: *maxConns,
	})
	// ReadTimeout covers connections that have not upgraded to WebSocket yet,
	// including a request body that never arrives. An upgrade clears it.
	hs := &http.Server{Addr: *addr, Handler: srv.Handler(), ReadTimeout: *helloTimeout}

	// The first signal stops new games and lets the running ones finish; the
	// second one exits at once.
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		srv.Stop() // before hs.Shutdown ends ListenAndServe and srv.Wait is called
		go func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = hs.Shutdown(shutdownCtx)
		}()
		<-signals
		slog.Warn("second signal: exiting without waiting for running games")
		os.Exit(1)
	}()

	slog.Info("listening", "addr", *addr, "data-dir", *dataDir)
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server failed", "err", err)
		os.Exit(1)
	}
	slog.Info("waiting for running games; a second signal exits at once and loses them")
	srv.Wait()
}
