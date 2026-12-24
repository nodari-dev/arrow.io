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
		case receivedServerMessage, isOpen := <-serverConnection.ServerMessages():
			if !isOpen {
				t.Fatal("channel closed early")
			}
			if receivedServerMessage.ReceivedAt.IsZero() {
				t.Fatal("message has no arrival time")
			}
			switch typedMessage := receivedServerMessage.ServerMessage.(type) {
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

func TestReaderKeepsNewestSnapshotsWhenNotDrained(t *testing.T) {
	const snapshotCount = 200
	serverDone := make(chan error, 1)
	httpServer := httptest.NewServer(http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		webSocketConnection, err := websocket.Accept(responseWriter, request, nil)
		if err != nil {
			serverDone <- err
			return
		}
		writeContext, cancelWrite := context.WithTimeout(request.Context(), testTimeout)
		defer cancelWrite()
		if err := webSocketConnection.Write(writeContext, websocket.MessageBinary, protocol.EncodeWelcomeMessage(protocol.WelcomeMessage{PlayerSlot: 1, TickCountPerSecond: simulation.TickCountPerSecond})); err != nil {
			serverDone <- err
			return
		}
		for tickNumber := uint32(1); tickNumber <= snapshotCount; tickNumber++ {
			if err := webSocketConnection.Write(writeContext, websocket.MessageBinary, protocol.EncodeSnapshotMessage(protocol.SnapshotMessage{TickNumber: tickNumber})); err != nil {
				serverDone <- err
				return
			}
		}
		// The close handshake completes only after the client's reader has read every frame before it.
		serverDone <- webSocketConnection.Close(websocket.StatusNormalClosure, "done")
	}))
	defer httpServer.Close()

	connectContext, cancelConnect := context.WithTimeout(context.Background(), testTimeout)
	defer cancelConnect()
	serverConnection, err := ConnectToServer(connectContext, "ws"+strings.TrimPrefix(httpServer.URL, "http"))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer serverConnection.CloseServerConnection()

	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("server: %v (reader blocked?)", err)
		}
	case <-time.After(testTimeout):
		t.Fatal("server did not finish: reader blocked on a full channel")
	}

	var receivedServerMessages []ReceivedServerMessage
	for receivedServerMessage := range serverConnection.ServerMessages() {
		receivedServerMessages = append(receivedServerMessages, receivedServerMessage)
	}
	if len(receivedServerMessages) != serverMessageBufferCount {
		t.Fatalf("buffered %d messages, want %d", len(receivedServerMessages), serverMessageBufferCount)
	}
	if _, isWelcome := receivedServerMessages[0].ServerMessage.(protocol.WelcomeMessage); !isWelcome {
		t.Fatalf("first message %T, want welcome kept", receivedServerMessages[0].ServerMessage)
	}
	for index, receivedServerMessage := range receivedServerMessages[1:] {
		snapshotMessage, isSnapshot := receivedServerMessage.ServerMessage.(protocol.SnapshotMessage)
		if wantTickNumber := uint32(snapshotCount - serverMessageBufferCount + 2 + index); !isSnapshot || snapshotMessage.TickNumber != wantTickNumber {
			t.Fatalf("message %d = %+v, want snapshot of tick %d", index+1, receivedServerMessage.ServerMessage, wantTickNumber)
		}
	}
}
