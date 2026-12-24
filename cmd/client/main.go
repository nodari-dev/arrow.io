//go:build js && wasm

// Command client is the Ebitengine browser client, compiled to WebAssembly.
package main

import (
	"context"
	"log"
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"

	"arrowio/internal/client"
	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

func main() {
	location := js.Global().Get("location")
	webSocketURL := client.WebSocketURLFromPageLocation(location.Get("protocol").String(), location.Get("host").String())

	var serverConnection *client.ServerConnection
	serverMessages := closedServerMessages()
	if openedServerConnection, err := client.ConnectToServer(context.Background(), webSocketURL); err != nil {
		log.Printf("connect failed: %v", err)
	} else {
		serverConnection = openedServerConnection
		serverMessages = openedServerConnection.ServerMessages()
	}

	ebiten.SetTPS(simulation.TickCountPerSecond)
	ebiten.SetCursorMode(ebiten.CursorModeHidden)
	if err := ebiten.RunGame(newGame(serverConnection, serverMessages)); err != nil {
		log.Fatal(err)
	}
}

// closedServerMessages stands in for a connection that never opened: the game reads it as a disconnect.
func closedServerMessages() <-chan protocol.ServerMessage {
	closedChannel := make(chan protocol.ServerMessage)
	close(closedChannel)
	return closedChannel
}
