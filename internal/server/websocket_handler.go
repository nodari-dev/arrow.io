package server

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

const (
	// MaximumIncomingMessageByteCount is the largest client message the server reads.
	MaximumIncomingMessageByteCount = 256
	// writeTimeoutSeconds bounds one WebSocket write.
	writeTimeoutSeconds = 5
	// timedMessageBufferCount is the capacity of each per-connection channel of messages waiting for delivery;
	// at very high simulated latency a full channel blocks the producer, which backpressures reads and drops snapshots.
	timedMessageBufferCount = 64
	// pingIntervalSeconds is how often the server pings each connection to find dead peers.
	pingIntervalSeconds = 5
	// pingTimeoutSeconds is how long a ping may wait for its pong before the connection is dropped.
	pingTimeoutSeconds = 5
)

// pingTimingOptions sets the dead-peer check; tests shorten it.
type pingTimingOptions struct {
	pingIntervalDuration time.Duration
	pingTimeoutDuration  time.Duration
}

// timedMessage is an outgoing message waiting for its simulated delivery time.
type timedMessage struct {
	deliveryTime time.Time
	messageBytes []byte
}

// timedPlayerInput is an input waiting for its simulated delivery time.
type timedPlayerInput struct {
	deliveryTime time.Time
	playerInput  simulation.PlayerInput
}

// NewWebSocketHandler serves one player per WebSocket connection.
func NewWebSocketHandler(matchRunner *MatchRunner, connectionLatencyOptions ConnectionLatencyOptions) http.Handler {
	return newWebSocketHandler(matchRunner, connectionLatencyOptions, pingTimingOptions{
		pingIntervalDuration: pingIntervalSeconds * time.Second,
		pingTimeoutDuration:  pingTimeoutSeconds * time.Second,
	})
}

func newWebSocketHandler(matchRunner *MatchRunner, connectionLatencyOptions ConnectionLatencyOptions, pingTimingOptions pingTimingOptions) http.Handler {
	return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
		webSocketConnection, err := websocket.Accept(responseWriter, request, nil)
		if err != nil {
			return
		}
		serveWebSocketConnection(request.Context(), webSocketConnection, matchRunner, connectionLatencyOptions, pingTimingOptions)
	})
}

func serveWebSocketConnection(requestContext context.Context, webSocketConnection *websocket.Conn, matchRunner *MatchRunner, connectionLatencyOptions ConnectionLatencyOptions, pingTimingOptions pingTimingOptions) {
	webSocketConnection.SetReadLimit(MaximumIncomingMessageByteCount)

	playerSlot, outgoingMessages, isJoined := matchRunner.JoinPlayer()
	if !isJoined {
		writeWebSocketMessage(requestContext, webSocketConnection, protocol.EncodeRejectedMessage(protocol.RejectedMessage{Reason: protocol.RejectedReasonFull}))
		webSocketConnection.Close(websocket.StatusTryAgainLater, "arena full")
		return
	}

	connectionContext, cancelConnection := context.WithCancel(requestContext)
	defer cancelConnection()

	// The seeds only need to differ between connections and directions.
	outgoingMessageDelayer := NewMessageDelayer(connectionLatencyOptions, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	incomingMessageDelayer := NewMessageDelayer(connectionLatencyOptions, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))

	welcomeBytes := protocol.EncodeWelcomeMessage(protocol.WelcomeMessage{PlayerSlot: playerSlot, TickCountPerSecond: simulation.TickCountPerSecond})
	timedOutgoingMessages := make(chan timedMessage, timedMessageBufferCount)

	var outgoingWaitGroup sync.WaitGroup
	outgoingWaitGroup.Go(func() {
		stampOutgoingMessages(connectionContext, welcomeBytes, outgoingMessages, outgoingMessageDelayer, timedOutgoingMessages)
	})
	outgoingWaitGroup.Go(func() {
		writeTimedMessages(connectionContext, webSocketConnection, timedOutgoingMessages)
	})
	outgoingWaitGroup.Go(func() {
		pingUntilPeerFails(connectionContext, webSocketConnection, pingTimingOptions)
	})

	var delayedPlayerInputs chan timedPlayerInput
	var incomingWaitGroup sync.WaitGroup
	if connectionLatencyOptions != (ConnectionLatencyOptions{}) {
		delayedPlayerInputs = make(chan timedPlayerInput, timedMessageBufferCount)
		incomingWaitGroup.Go(func() {
			deliverTimedPlayerInputs(connectionContext, matchRunner, playerSlot, delayedPlayerInputs)
		})
	}

	readPlayerInputs(connectionContext, webSocketConnection, matchRunner, playerSlot, incomingMessageDelayer, delayedPlayerInputs)

	// Stop the delayed deliverer before leaving so a stale input cannot reach a reused slot.
	cancelConnection()
	incomingWaitGroup.Wait()
	matchRunner.LeavePlayer(playerSlot)
	webSocketConnection.CloseNow()
	outgoingWaitGroup.Wait()
}

// readPlayerInputs reads client messages until the connection fails. Malformed
// messages are ignored. With a nil delayedPlayerInputs, inputs are queued directly.
func readPlayerInputs(connectionContext context.Context, webSocketConnection *websocket.Conn, matchRunner *MatchRunner, playerSlot uint8, incomingMessageDelayer *MessageDelayer, delayedPlayerInputs chan<- timedPlayerInput) {
	for {
		_, messageBytes, err := webSocketConnection.Read(connectionContext)
		if err != nil {
			return
		}
		playerInput, err := protocol.DecodeInputMessage(messageBytes)
		if err != nil {
			continue
		}
		if delayedPlayerInputs == nil {
			matchRunner.QueuePlayerInput(playerSlot, playerInput)
			continue
		}
		select {
		case delayedPlayerInputs <- timedPlayerInput{deliveryTime: incomingMessageDelayer.ComputeDeliveryTime(time.Now()), playerInput: playerInput}:
		case <-connectionContext.Done():
			return
		}
	}
}

// deliverTimedPlayerInputs queues each input at its delivery time, in order.
func deliverTimedPlayerInputs(connectionContext context.Context, matchRunner *MatchRunner, playerSlot uint8, delayedPlayerInputs <-chan timedPlayerInput) {
	for {
		select {
		case <-connectionContext.Done():
			return
		case delayedPlayerInput := <-delayedPlayerInputs:
			if !sleepUntil(connectionContext, delayedPlayerInput.deliveryTime) {
				return
			}
			matchRunner.QueuePlayerInput(playerSlot, delayedPlayerInput.playerInput)
		}
	}
}

// stampOutgoingMessages gives the welcome message and every match message a
// delivery time the moment it is produced, so waiting to write does not add up.
func stampOutgoingMessages(connectionContext context.Context, welcomeBytes []byte, outgoingMessages <-chan []byte, outgoingMessageDelayer *MessageDelayer, timedOutgoingMessages chan<- timedMessage) {
	defer close(timedOutgoingMessages)
	sendTimedMessage := func(messageBytes []byte) bool {
		select {
		case timedOutgoingMessages <- timedMessage{deliveryTime: outgoingMessageDelayer.ComputeDeliveryTime(time.Now()), messageBytes: messageBytes}:
			return true
		case <-connectionContext.Done():
			return false
		}
	}
	if !sendTimedMessage(welcomeBytes) {
		return
	}
	for messageBytes := range outgoingMessages {
		if !sendTimedMessage(messageBytes) {
			return
		}
	}
}

// writeTimedMessages writes each message at its delivery time. A write error
// closes the connection, which ends the read loop.
func writeTimedMessages(connectionContext context.Context, webSocketConnection *websocket.Conn, timedOutgoingMessages <-chan timedMessage) {
	for {
		select {
		case <-connectionContext.Done():
			return
		case outgoingMessage, isOpen := <-timedOutgoingMessages:
			if !isOpen {
				return
			}
			if !sleepUntil(connectionContext, outgoingMessage.deliveryTime) {
				return
			}
			if !writeWebSocketMessage(connectionContext, webSocketConnection, outgoingMessage.messageBytes) {
				webSocketConnection.CloseNow()
				return
			}
		}
	}
}

// pingUntilPeerFails pings the peer at a fixed interval. A ping that gets no pong in time
// drops the connection, which ends the read loop and frees the slot. It returns when the
// connection context ends. Pongs are processed by the concurrent read loop.
func pingUntilPeerFails(connectionContext context.Context, webSocketConnection *websocket.Conn, pingTimingOptions pingTimingOptions) {
	pingTicker := time.NewTicker(pingTimingOptions.pingIntervalDuration)
	defer pingTicker.Stop()
	for {
		select {
		case <-connectionContext.Done():
			return
		case <-pingTicker.C:
			pingContext, cancelPing := context.WithTimeout(connectionContext, pingTimingOptions.pingTimeoutDuration)
			err := webSocketConnection.Ping(pingContext)
			cancelPing()
			if err != nil {
				slog.Debug("websocket ping failed", "error", err)
				webSocketConnection.CloseNow()
				return
			}
		}
	}
}

func writeWebSocketMessage(parentContext context.Context, webSocketConnection *websocket.Conn, messageBytes []byte) bool {
	writeContext, cancelWrite := context.WithTimeout(parentContext, writeTimeoutSeconds*time.Second)
	defer cancelWrite()
	if err := webSocketConnection.Write(writeContext, websocket.MessageBinary, messageBytes); err != nil {
		slog.Debug("websocket write failed", "error", err)
		return false
	}
	return true
}

// sleepUntil waits for deliveryTime. It returns false if the context ends first.
func sleepUntil(connectionContext context.Context, deliveryTime time.Time) bool {
	waitDuration := time.Until(deliveryTime)
	if waitDuration <= 0 {
		return connectionContext.Err() == nil
	}
	waitTimer := time.NewTimer(waitDuration)
	defer waitTimer.Stop()
	select {
	case <-waitTimer.C:
		return true
	case <-connectionContext.Done():
		return false
	}
}
