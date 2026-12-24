package client

import (
	"context"
	"sync"
	"time"

	"github.com/coder/websocket"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

const (
	serverMessageBufferCount = 64
	playerInputBufferCount   = 8
	writeTimeoutSeconds      = 5
	closeTimeoutSeconds      = 1
)

// WebSocketURLFromPageLocation builds the game server URL from the page's protocol and host.
func WebSocketURLFromPageLocation(pageProtocol string, pageHost string) string {
	if pageProtocol == "https:" {
		return "wss://" + pageHost + "/ws"
	}
	return "ws://" + pageHost + "/ws"
}

// ServerConnection is a WebSocket link to the game server.
type ServerConnection struct {
	webSocketConnection *websocket.Conn
	serverMessages      chan protocol.ServerMessage
	playerInputs        chan simulation.PlayerInput
	cancelConnection    context.CancelFunc
	goroutinesDone      sync.WaitGroup
	closeOnce           sync.Once
}

// ConnectToServer dials the server and starts the reader and writer goroutines.
// The context bounds only the dial; call CloseServerConnection to disconnect.
func ConnectToServer(dialContext context.Context, webSocketURL string) (*ServerConnection, error) {
	webSocketConnection, _, err := websocket.Dial(dialContext, webSocketURL, nil)
	if err != nil {
		return nil, err
	}
	connectionContext, cancelConnection := context.WithCancel(context.Background())
	serverConnection := &ServerConnection{
		webSocketConnection: webSocketConnection,
		serverMessages:      make(chan protocol.ServerMessage, serverMessageBufferCount),
		playerInputs:        make(chan simulation.PlayerInput, playerInputBufferCount),
		cancelConnection:    cancelConnection,
	}
	serverConnection.goroutinesDone.Add(2)
	go serverConnection.readServerMessages(connectionContext)
	go serverConnection.writePlayerInputs(connectionContext)
	return serverConnection, nil
}

// ServerMessages is closed when the connection ends.
func (serverConnection *ServerConnection) ServerMessages() <-chan protocol.ServerMessage {
	return serverConnection.serverMessages
}

// SendPlayerInput queues an input without blocking; it is dropped when the queue is full.
func (serverConnection *ServerConnection) SendPlayerInput(playerInput simulation.PlayerInput) {
	select {
	case serverConnection.playerInputs <- playerInput:
	default:
	}
}

// CloseServerConnection closes the socket and stops both goroutines. It is safe to call twice.
func (serverConnection *ServerConnection) CloseServerConnection() {
	serverConnection.closeOnce.Do(func() {
		serverConnection.closeWebSocket()
		serverConnection.cancelConnection()
		serverConnection.goroutinesDone.Wait()
	})
}

// closeWebSocket sends a normal close frame, falling back to dropping the socket after a short timeout.
func (serverConnection *ServerConnection) closeWebSocket() {
	closeDone := make(chan struct{})
	go func() {
		defer close(closeDone)
		serverConnection.webSocketConnection.Close(websocket.StatusNormalClosure, "")
	}()
	select {
	case <-closeDone:
	case <-time.After(closeTimeoutSeconds * time.Second):
		serverConnection.webSocketConnection.CloseNow()
		<-closeDone
	}
}

func (serverConnection *ServerConnection) readServerMessages(connectionContext context.Context) {
	defer serverConnection.goroutinesDone.Done()
	defer close(serverConnection.serverMessages)
	defer serverConnection.cancelConnection()
	for {
		_, messageBytes, err := serverConnection.webSocketConnection.Read(connectionContext)
		if err != nil {
			return
		}
		serverMessage, err := protocol.DecodeServerMessage(messageBytes)
		if err != nil {
			continue
		}
		select {
		case serverConnection.serverMessages <- serverMessage:
		case <-connectionContext.Done():
			return
		}
	}
}

func (serverConnection *ServerConnection) writePlayerInputs(connectionContext context.Context) {
	defer serverConnection.goroutinesDone.Done()
	for {
		select {
		case <-connectionContext.Done():
			return
		case playerInput := <-serverConnection.playerInputs:
			writeContext, cancelWriteContext := context.WithTimeout(connectionContext, writeTimeoutSeconds*time.Second)
			err := serverConnection.webSocketConnection.Write(writeContext, websocket.MessageBinary, protocol.EncodeInputMessage(playerInput))
			cancelWriteContext()
			if err != nil {
				serverConnection.cancelConnection()
				return
			}
		}
	}
}
