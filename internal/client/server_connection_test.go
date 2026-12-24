package client

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arrowio/internal/protocol"
	"arrowio/internal/server"
	"arrowio/internal/simulation"
)

const testTimeout = 3 * time.Second

func TestWebSocketURLFromPageLocation(t *testing.T) {
	if got := WebSocketURLFromPageLocation("http:", "localhost:8080"); got != "ws://localhost:8080/ws" {
		t.Fatalf("got %q", got)
	}
	if got := WebSocketURLFromPageLocation("https:", "a.b"); got != "wss://a.b/ws" {
		t.Fatalf("got %q", got)
	}
}

func TestConnectToServerReceivesWelcome(t *testing.T) {
	matchRunner := server.NewMatchRunner()
	runTicksContext, cancelRunTicks := context.WithCancel(context.Background())
	runTicksDone := make(chan struct{})
	go func() {
		defer close(runTicksDone)
		matchRunner.RunTicks(runTicksContext)
	}()
	httpServer := httptest.NewServer(server.NewWebSocketHandler(matchRunner, server.ConnectionLatencyOptions{}))
	t.Cleanup(func() {
		httpServer.Close()
		cancelRunTicks()
		<-runTicksDone
	})

	connectContext, cancelConnect := context.WithTimeout(context.Background(), testTimeout)
	defer cancelConnect()
	serverConnection, err := ConnectToServer(connectContext, "ws"+strings.TrimPrefix(httpServer.URL, "http")+"/")
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer serverConnection.CloseServerConnection()

	receivedWelcome := false
	timeout := time.After(testTimeout)
	serverConnection.SendPlayerInput(simulation.PlayerInput{SequenceNumber: 1, MovementFlags: simulation.MovementFlagRight})
	for !receivedWelcome {
		select {
		case serverMessage, isOpen := <-serverConnection.ServerMessages():
			if !isOpen {
				t.Fatal("channel closed before welcome")
			}
			if welcomeMessage, isWelcome := serverMessage.(protocol.WelcomeMessage); isWelcome {
				if welcomeMessage.PlayerSlot != 0 {
					t.Fatalf("slot = %d", welcomeMessage.PlayerSlot)
				}
				receivedWelcome = true
			}
		case <-timeout:
			t.Fatal("timed out waiting for welcome")
		}
	}

	serverConnection.CloseServerConnection()
	serverConnection.CloseServerConnection()
	for range serverConnection.ServerMessages() {
	}
}
