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
	initialPositionXUnits := firstSnapshotMessage.Players[0].Position.X
	for sequenceNumber := uint32(1); sequenceNumber <= 5; sequenceNumber++ {
		writeBinaryMessage(t, webSocketConnection, protocol.EncodeInputMessage(newRightMovementPlayerInput(sequenceNumber)))
	}
	for range 60 {
		snapshotMessage := readSnapshotMessage(t, webSocketConnection)
		if snapshotMessage.Players[0].LastAppliedInputSequenceNumber > 0 && snapshotMessage.Players[0].Position.X > initialPositionXUnits {
			return
		}
	}
	t.Fatal("player never moved right")
}

func TestWebSocketHandlerIgnoresMalformedInput(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{})
	webSocketConnection := dialTestServer(t, httpServer)
	otherConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	readWelcomeMessage(t, otherConnection)
	writeBinaryMessage(t, webSocketConnection, []byte{0xff, 0xff, 0xff})
	writeBinaryMessage(t, webSocketConnection, []byte{})
	// A server envelope is an unknown message type for the server.
	writeBinaryMessage(t, webSocketConnection, protocol.EncodeWelcomeMessage(protocol.WelcomeMessage{PlayerSlot: 1, TickCountPerSecond: 30}))
	// The NaN input has a higher sequence number: if it were accepted, the valid input 3 would be dropped as stale.
	nonFiniteAimPlayerInput := newRightMovementPlayerInput(5)
	nonFiniteAimPlayerInput.AimAngleRadians = float32(math.NaN())
	writeBinaryMessage(t, webSocketConnection, protocol.EncodeInputMessage(nonFiniteAimPlayerInput))
	writeBinaryMessage(t, webSocketConnection, protocol.EncodeInputMessage(newRightMovementPlayerInput(3)))
	for range 60 {
		if readSnapshotMessage(t, webSocketConnection).Players[0].LastAppliedInputSequenceNumber == 3 {
			readSnapshotMessage(t, otherConnection)
			return
		}
	}
	t.Fatal("valid input after malformed ones was never applied")
}

func TestWebSocketHandlerClosesOversizedMessage(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{})
	firstConnection := dialTestServer(t, httpServer)
	secondConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, firstConnection)
	readWelcomeMessage(t, secondConnection)
	writeBinaryMessage(t, firstConnection, make([]byte, 1024))
	deadline := time.Now().Add(testReadTimeout)
	for time.Now().Before(deadline) {
		replacementConnection := dialTestServer(t, httpServer)
		if welcomeMessage, isWelcome := readServerMessage(t, replacementConnection).(protocol.WelcomeMessage); isWelcome && welcomeMessage.PlayerSlot == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("slot 0 was never freed after oversized message")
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
	startedAt := time.Now()
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	if elapsedDuration := time.Since(startedAt); elapsedDuration < 100*time.Millisecond {
		t.Fatalf("welcome arrived after %v, want at least 100ms", elapsedDuration)
	}
}

func TestWebSocketHandlerAcknowledgesInputWithSimulatedLatency(t *testing.T) {
	httpServer := startTestServer(t, ConnectionLatencyOptions{SimulatedLatencyMilliseconds: 100, SimulatedJitterMilliseconds: 10})
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	writeBinaryMessage(t, webSocketConnection, protocol.EncodeInputMessage(newRightMovementPlayerInput(1)))
	for range 60 {
		if readSnapshotMessage(t, webSocketConnection).Players[0].LastAppliedInputSequenceNumber == 1 {
			return
		}
	}
	t.Fatal("delayed input was never acknowledged")
}

func isSlotJoined(matchRunner *MatchRunner, playerSlot uint8) bool {
	matchRunner.mutex.Lock()
	defer matchRunner.mutex.Unlock()
	return matchRunner.isJoinedBySlot[playerSlot]
}

func startShortPingTestServer(t *testing.T) (*httptest.Server, *MatchRunner) {
	t.Helper()
	matchRunner := NewMatchRunner()
	httpServer := httptest.NewServer(newWebSocketHandler(matchRunner, ConnectionLatencyOptions{}, pingTimingOptions{
		pingIntervalDuration: 20 * time.Millisecond,
		pingTimeoutDuration:  50 * time.Millisecond,
	}))
	t.Cleanup(httpServer.Close)
	return httpServer, matchRunner
}

func TestWebSocketHandlerDropsPeerThatStopsAnsweringPings(t *testing.T) {
	httpServer, matchRunner := startShortPingTestServer(t)
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	// The client no longer reads, so it never answers pings.
	deadline := time.Now().Add(testReadTimeout)
	for isSlotJoined(matchRunner, 0) {
		if time.Now().After(deadline) {
			t.Fatal("dead peer still holds its slot")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWebSocketHandlerKeepsPeerThatAnswersPings(t *testing.T) {
	httpServer, matchRunner := startShortPingTestServer(t)
	webSocketConnection := dialTestServer(t, httpServer)
	readWelcomeMessage(t, webSocketConnection)
	readContext, cancelRead := context.WithCancel(context.Background())
	readDone := make(chan error, 1)
	go func() {
		for {
			if _, _, err := webSocketConnection.Read(readContext); err != nil {
				readDone <- err
				return
			}
		}
	}()
	time.Sleep(300 * time.Millisecond) // about 15 ping intervals
	if !isSlotJoined(matchRunner, 0) {
		t.Fatal("live peer was dropped")
	}
	select {
	case err := <-readDone:
		t.Fatalf("connection ended: %v", err)
	default:
	}
	cancelRead()
	<-readDone
}
