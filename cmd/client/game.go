//go:build js && wasm

package main

import (
	"math"
	"syscall/js"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"arrowio/internal/client"
	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

// game is the Ebitengine game: it owns the connection state and drives prediction, interpolation and drawing.
type game struct {
	serverConnection   *client.ServerConnection
	serverMessages     <-chan protocol.ServerMessage
	inputSequencer     client.InputSequencer
	movementPredictor  *client.MovementPredictor
	snapshotBuffer     *client.SnapshotBuffer
	roundTripEstimator *client.RoundTripEstimator

	connection            connectionState
	playerSlot            uint8
	aimAngleRadians       float32
	lastUpdateAt          time.Time
	publishedStatus       string
	isDebugOverlayVisible bool
}

func newGame(serverConnection *client.ServerConnection, serverMessages <-chan protocol.ServerMessage) *game {
	return &game{
		serverConnection:   serverConnection,
		serverMessages:     serverMessages,
		movementPredictor:  client.NewMovementPredictor(),
		snapshotBuffer:     client.NewSnapshotBuffer(),
		roundTripEstimator: client.NewRoundTripEstimator(),
	}
}

// Update runs once per tick: it reads server messages, sends the local input and publishes the status.
func (game *game) Update() error {
	now := time.Now()
	game.lastUpdateAt = now
	game.drainServerMessages(now)
	if game.connection.hasWelcome && !game.connection.isFull && !game.connection.isDisconnected {
		game.sendLocalInput(now)
	}
	game.updateDebugOverlayVisibility()
	game.publishStatus()
	return nil
}

func (game *game) drainServerMessages(now time.Time) {
	for {
		select {
		case serverMessage, isOpen := <-game.serverMessages:
			if !isOpen {
				game.connection.isDisconnected = true
				return
			}
			game.handleServerMessage(serverMessage, now)
		default:
			return
		}
	}
}

func (game *game) handleServerMessage(serverMessage protocol.ServerMessage, now time.Time) {
	switch message := serverMessage.(type) {
	case protocol.WelcomeMessage:
		game.connection.hasWelcome = true
		game.playerSlot = message.PlayerSlot
	case protocol.RejectedMessage:
		game.connection.isFull = true
	case protocol.SnapshotMessage:
		game.snapshotBuffer.AddSnapshot(message, now)
		if !game.connection.hasWelcome {
			return
		}
		ownPlayer := message.Players[game.playerSlot]
		game.roundTripEstimator.RecordInputAcknowledged(ownPlayer.LastAppliedInputSequenceNumber, now)
		game.movementPredictor.ReconcileWithServerState(ownPlayer.Position, ownPlayer.LastAppliedInputSequenceNumber, message.Phase)
	}
}

func (game *game) sendLocalInput(now time.Time) {
	movementFlags := movementFlagsFromKeys(
		isAnyKeyHeld(ebiten.KeyW, ebiten.KeyArrowUp),
		isAnyKeyHeld(ebiten.KeyS, ebiten.KeyArrowDown),
		isAnyKeyHeld(ebiten.KeyA, ebiten.KeyArrowLeft),
		isAnyKeyHeld(ebiten.KeyD, ebiten.KeyArrowRight),
	)
	cursorX, cursorY := ebiten.CursorPosition()
	predictedPosition := game.movementPredictor.PredictedPosition()
	game.aimAngleRadians = float32(math.Atan2(float64(float32(cursorY)-predictedPosition.Y), float64(float32(cursorX)-predictedPosition.X)))

	playerInput := game.inputSequencer.NextPlayerInput(movementFlags, game.aimAngleRadians, ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft))
	game.serverConnection.SendPlayerInput(playerInput)
	game.roundTripEstimator.RecordInputSent(playerInput.SequenceNumber, now)
	game.movementPredictor.ApplyLocalInput(playerInput, game.latestPhase())
}

func (game *game) latestPhase() simulation.Phase {
	latestSnapshot, _ := game.snapshotBuffer.LatestSnapshot()
	return latestSnapshot.Phase
}

func (game *game) publishStatus() {
	latestSnapshot, hasSnapshot := game.snapshotBuffer.LatestSnapshot()
	status := statusFromState(game.connection, latestSnapshot, hasSnapshot)
	if status == game.publishedStatus {
		return
	}
	game.publishedStatus = status
	js.Global().Set("arrowioStatus", status)
}

// tickFraction is how far the current frame is between two updates, clamped to [0, 1].
func (game *game) tickFraction() float32 {
	elapsedSeconds := time.Since(game.lastUpdateAt).Seconds()
	return float32(min(max(elapsedSeconds*simulation.TickCountPerSecond, 0), 1))
}

// Layout fixes the logical screen to the world size so the cursor is in world coordinates.
func (game *game) Layout(outsideWidthPixels int, outsideHeightPixels int) (int, int) {
	return simulation.WorldWidthUnits, simulation.WorldHeightUnits
}

func isAnyKeyHeld(keys ...ebiten.Key) bool {
	for _, key := range keys {
		if ebiten.IsKeyPressed(key) {
			return true
		}
	}
	return false
}
