//go:build js && wasm

package main

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"arrowio/internal/client"
	"arrowio/internal/client/clientstatus"
	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

const (
	aimLineLengthUnits             = 30
	arrowLineLengthUnits           = 12
	healthBarWidthUnits            = 40
	healthBarHeightUnits           = 5
	healthBarOffsetUnits           = 12
	crosshairHalfSizeUnits         = 6
	boundaryThicknessUnits         = 4
	centerTextScale                = 3
	debugTextCharacterWidthPixels  = 6
	debugTextCharacterHeightPixels = 16
)

var (
	backgroundColor = color.RGBA{24, 26, 32, 255}
	boundaryColor   = color.RGBA{90, 96, 110, 255}
	wallColor       = color.RGBA{70, 76, 90, 255}
	ownColor        = color.RGBA{60, 130, 240, 255}
	opponentColor   = color.RGBA{230, 70, 70, 255}
	arrowColor      = color.RGBA{240, 220, 120, 255}
	healthBackColor = color.RGBA{50, 50, 50, 255}
	healthColor     = color.RGBA{80, 200, 100, 255}
	textColor       = color.RGBA{240, 240, 240, 255}
)

// Draw renders the arena, players, arrows and messages.
func (game *game) Draw(screen *ebiten.Image) {
	screen.Fill(backgroundColor)
	drawArena(screen)

	latestSnapshot, hasSnapshot := game.snapshotBuffer.LatestSnapshot()
	if interpolatedView, hasView := game.snapshotBuffer.InterpolateView(time.Now()); hasView && game.connectionState.HasWelcome {
		game.drawPlayers(screen, latestSnapshot.Players, interpolatedView)
		drawArrows(screen, interpolatedView)
		ownRoundWinCount := latestSnapshot.Players[game.playerSlot].RoundWinCount
		opponentRoundWinCount := latestSnapshot.Players[1-game.playerSlot].RoundWinCount
		ebitenutil.DebugPrintAt(screen, fmt.Sprintf("%d : %d", ownRoundWinCount, opponentRoundWinCount), simulation.WorldWidthUnits/2-20, 8)
	}
	game.drawCenterText(screen, clientstatus.CenterText(game.connectionState, game.playerSlot, latestSnapshot, hasSnapshot))
	drawCrosshair(screen)
	if game.isDebugOverlayVisible {
		game.drawDebugOverlay(screen)
	}
}

func drawArena(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, 0, 0, simulation.WorldWidthUnits, boundaryThicknessUnits, boundaryColor, false)
	vector.DrawFilledRect(screen, 0, simulation.WorldHeightUnits-boundaryThicknessUnits, simulation.WorldWidthUnits, boundaryThicknessUnits, boundaryColor, false)
	vector.DrawFilledRect(screen, 0, 0, boundaryThicknessUnits, simulation.WorldHeightUnits, boundaryColor, false)
	vector.DrawFilledRect(screen, simulation.WorldWidthUnits-boundaryThicknessUnits, 0, boundaryThicknessUnits, simulation.WorldHeightUnits, boundaryColor, false)
	for _, wall := range simulation.ArenaWalls {
		vector.DrawFilledRect(screen, wall.Minimum.X, wall.Minimum.Y, wall.Maximum.X-wall.Minimum.X, wall.Maximum.Y-wall.Minimum.Y, wallColor, false)
	}
}

func (game *game) drawPlayers(screen *ebiten.Image, snapshotPlayers [simulation.PlayerSlotCount]protocol.SnapshotPlayer, interpolatedView client.InterpolatedView) {
	ownSlot := game.playerSlot
	opponentSlot := 1 - ownSlot

	ownPosition := game.movementPredictor.DisplayedPosition(game.tickFraction())
	drawPlayer(screen, ownPosition, game.aimAngleRadians, snapshotPlayers[ownSlot].HealthPointCount, ownColor)
	if snapshotPlayers[opponentSlot].IsPresent {
		drawPlayer(screen, interpolatedView.PlayerPositions[opponentSlot], interpolatedView.PlayerAimAngleRadians[opponentSlot], interpolatedView.PlayerHealthPointCounts[opponentSlot], opponentColor)
	}
}

func drawPlayer(screen *ebiten.Image, position simulation.Vector, aimAngleRadians float32, healthPointCount uint8, playerColor color.Color) {
	vector.DrawFilledCircle(screen, position.X, position.Y, simulation.PlayerRadiusUnits, playerColor, true)
	aimEnd := position.Add(simulation.VectorFromAngle(aimAngleRadians).Scale(simulation.PlayerRadiusUnits + aimLineLengthUnits))
	vector.StrokeLine(screen, position.X, position.Y, aimEnd.X, aimEnd.Y, 2, textColor, true)

	barLeft := position.X - healthBarWidthUnits/2
	barTop := position.Y - simulation.PlayerRadiusUnits - healthBarOffsetUnits
	healthFraction := float32(healthPointCount) / simulation.MaximumHealthPointCount
	vector.DrawFilledRect(screen, barLeft, barTop, healthBarWidthUnits, healthBarHeightUnits, healthBackColor, false)
	vector.DrawFilledRect(screen, barLeft, barTop, healthBarWidthUnits*healthFraction, healthBarHeightUnits, healthColor, false)
}

func drawArrows(screen *ebiten.Image, interpolatedView client.InterpolatedView) {
	for _, arrow := range interpolatedView.Arrows {
		tail := arrow.Position.Subtract(arrow.Velocity.Normalize().Scale(arrowLineLengthUnits))
		vector.StrokeLine(screen, tail.X, tail.Y, arrow.Position.X, arrow.Position.Y, 3, arrowColor, true)
	}
}

// drawCenterText draws the text scaled up; the rendered text image is rebuilt only when the text changes.
func (game *game) drawCenterText(screen *ebiten.Image, text string) {
	if text == "" {
		return
	}
	if text != game.centerTextCacheKey {
		textWidthPixels := len([]rune(text)) * debugTextCharacterWidthPixels
		game.centerTextImage = ebiten.NewImage(textWidthPixels, debugTextCharacterHeightPixels)
		ebitenutil.DebugPrintAt(game.centerTextImage, text, 0, 0)
		game.centerTextCacheKey = text
	}
	textWidthPixels := game.centerTextImage.Bounds().Dx()
	drawImageOptions := &ebiten.DrawImageOptions{}
	drawImageOptions.GeoM.Scale(centerTextScale, centerTextScale)
	drawImageOptions.GeoM.Translate(float64(simulation.WorldWidthUnits-textWidthPixels*centerTextScale)/2, simulation.WorldHeightUnits/2-120)
	screen.DrawImage(game.centerTextImage, drawImageOptions)
}

func drawCrosshair(screen *ebiten.Image) {
	cursorX, cursorY := ebiten.CursorPosition()
	x, y := float32(cursorX), float32(cursorY)
	vector.StrokeLine(screen, x-crosshairHalfSizeUnits, y, x+crosshairHalfSizeUnits, y, 1, textColor, false)
	vector.StrokeLine(screen, x, y-crosshairHalfSizeUnits, x, y+crosshairHalfSizeUnits, 1, textColor, false)
}
