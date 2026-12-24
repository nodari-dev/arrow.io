package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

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

	testTimeoutChannel := time.After(testTimeout)
	receivedWelcome := false
	isInputApplied := false
	for !receivedWelcome || !isInputApplied {
		select {
		case serverMessage, isOpen := <-serverConnection.ServerMessages():
			if !isOpen {
				t.Fatal("channel closed early")
			}
			switch typedMessage := serverMessage.(type) {
			case protocol.WelcomeMessage:
				if typedMessage.PlayerSlot != 0 {
					t.Fatalf("slot = %d", typedMessage.PlayerSlot)
				}
				receivedWelcome = true
				serverConnection.SendPlayerInput(simulation.PlayerInput{SequenceNumber: 1, MovementFlags: simulation.MovementFlagRight})
			case protocol.SnapshotMessage:
				if receivedWelcome && typedMessage.Players[0].LastAppliedInputSequenceNumber >= 1 {
					isInputApplied = true
				}
			}
		case <-testTimeoutChannel:
			t.Fatalf("timed out: welcome=%v inputApplied=%v", receivedWelcome, isInputApplied)
		}
	}

	serverConnection.CloseServerConnection()
	serverConnection.CloseServerConnection()
	for range serverConnection.ServerMessages() {
	}
}

func TestServerMessagesClosesWhenServerCloses(t *testing.T) {
	httpServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		webSocketConnection, err := websocket.Accept(responseWriter, request, nil)
		if err != nil {
			return
		}
		webSocketConnection.Close(websocket.StatusNormalClosure, "bye")
	}))
	defer httpServer.Close()

	connectContext, cancelConnect := context.WithTimeout(context.Background(), testTimeout)
	defer cancelConnect()
	serverConnection, err := ConnectToServer(connectContext, "ws"+strings.TrimPrefix(httpServer.URL, "http"))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer serverConnection.CloseServerConnection()

	testTimeoutChannel := time.After(testTimeout)
	for {
		select {
		case _, isOpen := <-serverConnection.ServerMessages():
			if !isOpen {
				return
			}
		case <-testTimeoutChannel:
			t.Fatal("ServerMessages not closed after server closed")
		}
	}
}
