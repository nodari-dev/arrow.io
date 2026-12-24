//go:build js && wasm

package main

import (
	"math"
	"syscall/js"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"arrowio/internal/client"
	"arrowio/internal/client/clientstatus"
	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

// game is the Ebitengine game: it owns the connection state and drives prediction, interpolation and drawing.
type game struct {
	serverConnection   *client.ServerConnection
	serverMessages     <-chan client.ReceivedServerMessage
	inputSequencer     client.InputSequencer
	movementPredictor  *client.MovementPredictor
	snapshotBuffer     *client.SnapshotBuffer
	roundTripEstimator *client.RoundTripEstimator

	connectionState       clientstatus.ConnectionState
	playerSlot            uint8
	aimAngleRadians       float32
	lastUpdateAt          time.Time
	publishedStatus       string
	centerTextImageCache  textImageCache
	scoreTextImageCache   textImageCache
	isDebugOverlayVisible bool
}

func newGame(serverConnection *client.ServerConnection, serverMessages <-chan client.ReceivedServerMessage) *game {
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
	game.drainServerMessages()
	if game.connectionState.HasWelcome && !game.connectionState.IsFull && !game.connectionState.IsDisconnected {
		game.sendLocalInput(now)
	}
	game.updateDebugOverlayVisibility()
	game.publishStatus()
	return nil
}

func (game *game) drainServerMessages() {
	for {
		select {
		case receivedServerMessage, isOpen := <-game.serverMessages:
			if !isOpen {
				game.connectionState.IsDisconnected = true
				return
			}
			game.handleServerMessage(receivedServerMessage.ServerMessage, receivedServerMessage.ReceivedAt)
		default:
			return
		}
	}
}

func (game *game) handleServerMessage(serverMessage protocol.ServerMessage, receivedAt time.Time) {
	switch message := serverMessage.(type) {
	case protocol.WelcomeMessage:
		game.connectionState.HasWelcome = true
		game.playerSlot = message.PlayerSlot
	case protocol.RejectedMessage:
		game.connectionState.IsFull = true
	case protocol.SnapshotMessage:
		game.snapshotBuffer.AddSnapshot(message, receivedAt)
		if !game.connectionState.HasWelcome {
			return
		}
		ownSnapshotPlayer := message.Players[game.playerSlot]
		game.roundTripEstimator.RecordInputAcknowledged(ownSnapshotPlayer.LastAppliedInputSequenceNumber, receivedAt)
		game.movementPredictor.ReconcileWithServerState(ownSnapshotPlayer.Position, ownSnapshotPlayer.LastAppliedInputSequenceNumber, message.Phase)
	}
}

func (game *game) sendLocalInput(now time.Time) {
	movementFlags := clientstatus.MovementFlagsFromKeys(
		isAnyKeyHeld(ebiten.KeyW, ebiten.KeyArrowUp),
		isAnyKeyHeld(ebiten.KeyS, ebiten.KeyArrowDown),
		isAnyKeyHeld(ebiten.KeyA, ebiten.KeyArrowLeft),
		isAnyKeyHeld(ebiten.KeyD, ebiten.KeyArrowRight),
	)
	cursorXUnits, cursorYUnits := ebiten.CursorPosition()
	predictedPosition := game.movementPredictor.PredictedPosition()
	game.aimAngleRadians = float32(math.Atan2(float64(float32(cursorYUnits)-predictedPosition.Y), float64(float32(cursorXUnits)-predictedPosition.X)))

	playerInput := game.inputSequencer.NextPlayerInput(movementFlags, game.aimAngleRadians, ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft))
	game.serverConnection.SendPlayerInput(playerInput)
	game.roundTripEstimator.RecordInputSent(playerInput.SequenceNumber, now)
	// latestPhase trails the server by about half a round trip. At Countdown -> Round the first
	// inputs are applied here without movement while the server, already in Round, moves them;
	// the next reconcile replays them in Round, giving a small, smoothed forward correction.
	game.movementPredictor.ApplyLocalInput(playerInput, game.latestPhase())
}

func (game *game) latestPhase() simulation.Phase {
	latestSnapshotMessage, _ := game.snapshotBuffer.LatestSnapshot()
	return latestSnapshotMessage.Phase
}

func (game *game) publishStatus() {
	latestSnapshotMessage, hasSnapshot := game.snapshotBuffer.LatestSnapshot()
	status := clientstatus.StatusFromState(game.connectionState, latestSnapshotMessage, hasSnapshot)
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
