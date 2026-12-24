package server

import (
	"context"
	"math"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

const testReadTimeout = 2 * time.Second

func startTestServer(t *testing.T, connectionLatencyOptions ConnectionLatencyOptions) *httptest.Server {
	t.Helper()
	matchRunner := NewMatchRunner()
	runTicksContext, cancelRunTicks := context.WithCancel(context.Background())
	runTicksDone := make(chan struct{})
	go func() {
		defer close(runTicksDone)
		matchRunner.RunTicks(runTicksContext)
	}()
	httpServer := httptest.NewServer(NewWebSocketHandler(matchRunner, connectionLatencyOptions))
	t.Cleanup(func() {
		httpServer.Close()
		cancelRunTicks()
		<-runTicksDone
	})
	return httpServer
}

func dialTestServer(t *testing.T, httpServer *httptest.Server) *websocket.Conn {
	t.Helper()
	dialContext, cancelDial := context.WithTimeout(context.Background(), testReadTimeout)
	defer cancelDial()
	webSocketConnection, _, err := websocket.Dial(dialContext, "ws"+strings.TrimPrefix(httpServer.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { webSocketConnection.CloseNow() })
	return webSocketConnection
}

func readServerMessage(t *testing.T, webSocketConnection *websocket.Conn) protocol.ServerMessage {
	t.Helper()
	readContext, cancelRead := context.WithTimeout(context.Background(), testReadTimeout)
	defer cancelRead()
	_, messageBytes, err := webSocketConnection.Read(readContext)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	serverMessage, err := protocol.DecodeServerMessage(messageBytes)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	return serverMessage
}

func readWelcomeMessage(t *testing.T, webSocketConnection *websocket.Conn) protocol.WelcomeMessage {
	t.Helper()
	welcomeMessage, isWelcome := readServerMessage(t, webSocketConnection).(protocol.WelcomeMessage)
	if !isWelcome {
		t.Fatal("expected welcome message")
	}
	return welcomeMessage
}

func readSnapshotMessage(t *testing.T, webSocketConnection *websocket.Conn) protocol.SnapshotMessage {
	t.Helper()
	for {
		serverMessage := readServerMessage(t, webSocketConnection)
		if snapshotMessage, isSnapshot := serverMessage.(protocol.SnapshotMessage); isSnapshot {
			return snapshotMessage
		}
	}
}

func writeBinaryMessage(t *testing.T, webSocketConnection *websocket.Conn, messageBytes []byte) {
	t.Helper()
	writeContext, cancelWrite := context.WithTimeout(context.Background(), testReadTimeout)
	defer cancelWrite()
	if err := webSocketConnection.Write(writeContext, websocket.MessageBinary, messageBytes); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestWebSocketHandlerWelcomesTwoAndRejectsThird(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{})
	for expectedSlot := uint8(0); expectedSlot < simulation.PlayerSlotCount; expectedSlot++ {
		welcomeMessage := readWelcomeMessage(t, dialTestServer(t, httpServer))
		if welcomeMessage.PlayerSlot != expectedSlot || welcomeMessage.TickCountPerSecond != simulation.TickCountPerSecond {
			t.Fatalf("welcome %+v, want slot %d", welcomeMessage, expectedSlot)
		}
	}
	thirdConnection := dialTestServer(t, httpServer)
	rejectedMessage, isRejected := readServerMessage(t, thirdConnection).(protocol.RejectedMessage)
	if !isRejected || rejectedMessage.Reason != protocol.RejectedReasonFull {
		t.Fatalf("expected rejected full, got %+v", rejectedMessage)
	}
	readContext, cancelRead := context.WithTimeout(context.Background(), testReadTimeout)
	defer cancelRead()
	_, _, err := thirdConnection.Read(readContext)
	if websocket.CloseStatus(err) != websocket.StatusTryAgainLater {
		t.Fatalf("close status %v, want try again later (err %v)", websocket.CloseStatus(err), err)
	}
}

func TestWebSocketHandlerMovesPlayerFromInput(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{})
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	firstSnapshotMessage := readSnapshotMessage(t, webSocketConnection)
	initialPositionX := firstSnapshotMessage.Players[0].Position.X
	for sequenceNumber := uint32(1); sequenceNumber <= 5; sequenceNumber++ {
		writeBinaryMessage(t, webSocketConnection, protocol.EncodeInputMessage(newRightMovementPlayerInput(sequenceNumber)))
	}
	for range 60 {
		snapshotMessage := readSnapshotMessage(t, webSocketConnection)
		if snapshotMessage.Players[0].LastAppliedInputSequenceNumber > 0 && snapshotMessage.Players[0].Position.X > initialPositionX {
			return
		}
	}
	t.Fatal("player never moved right")
}

func TestWebSocketHandlerIgnoresMalformedInput(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{})
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	writeBinaryMessage(t, webSocketConnection, []byte{0xff, 0xff, 0xff})
	writeBinaryMessage(t, webSocketConnection, []byte{})
	nonFiniteAimPlayerInput := newRightMovementPlayerInput(1)
	nonFiniteAimPlayerInput.AimAngleRadians = float32(math.NaN())
	writeBinaryMessage(t, webSocketConnection, protocol.EncodeInputMessage(nonFiniteAimPlayerInput))
	writeBinaryMessage(t, webSocketConnection, protocol.EncodeInputMessage(newRightMovementPlayerInput(2)))
	for range 60 {
		if readSnapshotMessage(t, webSocketConnection).Players[0].LastAppliedInputSequenceNumber == 2 {
			return
		}
	}
	t.Fatal("valid input after malformed ones was never applied")
}

func TestWebSocketHandlerClosesOversizedMessage(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{})
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	writeBinaryMessage(t, webSocketConnection, make([]byte, 1024))
	deadline := time.Now().Add(testReadTimeout)
	for {
		readContext, cancelRead := context.WithDeadline(context.Background(), deadline)
		_, _, err := webSocketConnection.Read(readContext)
		isTimedOut := readContext.Err() != nil
		cancelRead()
		if err != nil {
			if isTimedOut {
				t.Fatal("connection was not closed after oversized message")
			}
			break
		}
	}
	replacementConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, replacementConnection)
}

func TestWebSocketHandlerFreesSlotOnDisconnect(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{})
	firstConnection := dialTestServer(t, httpServer)
	secondConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, firstConnection)
	readWelcomeMessage(t, secondConnection)
	if err := firstConnection.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Logf("close: %v", err)
	}
	deadline := time.Now().Add(testReadTimeout)
	for time.Now().Before(deadline) {
		replacementConnection := dialTestServer(t, httpServer)
		if _, isWelcome := readServerMessage(t, replacementConnection).(protocol.WelcomeMessage); isWelcome {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("slot was never freed")
}

func TestWebSocketHandlerDelaysMessagesWithSimulatedLatency(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{SimulatedLatencyMilliseconds: 200})
	startTime := time.Now()
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	if elapsed := time.Since(startTime); elapsed < 100*time.Millisecond {
		t.Fatalf("welcome arrived after %v, want at least 100ms", elapsed)
	}
}
