//go:build js && wasm

package main

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"arrowio/internal/client/clientstatus"
)

func (game *game) updateDebugOverlayVisibility() {
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		game.isDebugOverlayVisible = !game.isDebugOverlayVisible
	}
}

func (game *game) drawDebugOverlay(screen *ebiten.Image) {
	pingText := "ping --"
	if roundTripMilliseconds, hasSample := game.roundTripEstimator.RoundTripMilliseconds(); hasSample {
		pingText = fmt.Sprintf("ping %.0f ms", roundTripMilliseconds)
	}
	latestSnapshot, _ := game.snapshotBuffer.LatestSnapshot()
	debugText := fmt.Sprintf("%s\ntick %d\nfps %.0f\ncorrection %.1f units\npending inputs %d\nslot %d\nphase %s",
		pingText,
		latestSnapshot.TickNumber,
		ebiten.ActualFPS(),
		game.movementPredictor.LastCorrectionDistanceUnits(),
		game.movementPredictor.PendingInputCount(),
		game.playerSlot,
		clientstatus.PhaseName(latestSnapshot.Phase),
	)
	ebitenutil.DebugPrintAt(screen, debugText, 8, 8)
}
