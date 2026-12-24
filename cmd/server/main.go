// Command server runs the arena: static files on / and the game WebSocket on /ws.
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

	"arrowio/internal/server"
)

const (
	shutdownTimeoutSeconds   = 5
	readHeaderTimeoutSeconds = 5
)

func main() {
	address := flag.String("address", ":8080", "listen address")
	webDirectory := flag.String("web-directory", "web", "directory of static client files")
	simulatedLatencyMilliseconds := flag.Int("simulated-latency-milliseconds", 0, "simulated round-trip latency")
	simulatedJitterMilliseconds := flag.Int("simulated-jitter-milliseconds", 0, "simulated jitter per direction")
	flag.Parse()

	shutdownContext, stopSignalHandling := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignalHandling()

	matchRunner := server.NewMatchRunner()
	go matchRunner.RunTicks(shutdownContext)

	serveMux := http.NewServeMux()
	serveMux.Handle("/", http.FileServer(http.Dir(*webDirectory)))
	serveMux.Handle("/ws", server.NewWebSocketHandler(matchRunner, server.ConnectionLatencyOptions{
		SimulatedLatencyMilliseconds: *simulatedLatencyMilliseconds,
		SimulatedJitterMilliseconds:  *simulatedJitterMilliseconds,
	}))
	httpServer := &http.Server{Addr: *address, Handler: serveMux, ReadHeaderTimeout: readHeaderTimeoutSeconds * time.Second}

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-shutdownContext.Done()
		gracefulContext, cancelGraceful := context.WithTimeout(context.Background(), shutdownTimeoutSeconds*time.Second)
		defer cancelGraceful()
		if err := httpServer.Shutdown(gracefulContext); err != nil {
			slog.Error("shutdown failed", "error", err)
		}
	}()

	slog.Info("listening", "address", *address)
	if err := httpServer.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
	<-shutdownDone
	slog.Info("stopped")
}
