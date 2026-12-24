//go:build js && wasm

package main

import (
	"fmt"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"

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
	if hasSnapshot && game.connection.hasWelcome {
		game.drawPlayers(screen, latestSnapshot.Players)
		game.drawArrows(screen)
		ownScore := latestSnapshot.Players[game.playerSlot].RoundWinCount
		opponentScore := latestSnapshot.Players[1-game.playerSlot].RoundWinCount
		ebitenutil.DebugPrintAt(screen, fmt.Sprintf("%d : %d", ownScore, opponentScore), simulation.WorldWidthUnits/2-20, 8)
	}
	drawCenterText(screen, centerText(game.connection, game.playerSlot, latestSnapshot, hasSnapshot))
	drawCrosshair(screen)
	if game.isDebugOverlayVisible {
		game.drawDebugOverlay(screen)
	}
}

func drawArena(screen *ebiten.Image) {
	const thickness = boundaryThicknessUnits
	vector.DrawFilledRect(screen, 0, 0, simulation.WorldWidthUnits, thickness, boundaryColor, false)
	vector.DrawFilledRect(screen, 0, simulation.WorldHeightUnits-thickness, simulation.WorldWidthUnits, thickness, boundaryColor, false)
	vector.DrawFilledRect(screen, 0, 0, thickness, simulation.WorldHeightUnits, boundaryColor, false)
	vector.DrawFilledRect(screen, simulation.WorldWidthUnits-thickness, 0, thickness, simulation.WorldHeightUnits, boundaryColor, false)
	for _, wall := range simulation.ArenaWalls {
		vector.DrawFilledRect(screen, wall.Minimum.X, wall.Minimum.Y, wall.Maximum.X-wall.Minimum.X, wall.Maximum.Y-wall.Minimum.Y, wallColor, false)
	}
}

func (game *game) drawPlayers(screen *ebiten.Image, snapshotPlayers [simulation.PlayerSlotCount]protocol.SnapshotPlayer) {
	view, hasView := game.snapshotBuffer.InterpolateView(time.Now())
	ownSlot := game.playerSlot
	opponentSlot := 1 - ownSlot

	ownPosition := game.movementPredictor.DisplayedPosition(game.tickFraction())
	drawPlayer(screen, ownPosition, game.aimAngleRadians, snapshotPlayers[ownSlot].HealthPointCount, ownColor)
	if hasView && snapshotPlayers[opponentSlot].IsPresent {
		drawPlayer(screen, view.PlayerPositions[opponentSlot], view.PlayerAimAngleRadians[opponentSlot], snapshotPlayers[opponentSlot].HealthPointCount, opponentColor)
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

func (game *game) drawArrows(screen *ebiten.Image) {
	view, hasView := game.snapshotBuffer.InterpolateView(time.Now())
	if !hasView {
		return
	}
	for _, arrow := range view.Arrows {
		tail := arrow.Position.Subtract(arrow.Velocity.Normalize().Scale(arrowLineLengthUnits))
		vector.StrokeLine(screen, tail.X, tail.Y, arrow.Position.X, arrow.Position.Y, 3, arrowColor, true)
	}
}

func drawCenterText(screen *ebiten.Image, text string) {
	if text == "" {
		return
	}
	textWidthPixels := len([]rune(text)) * debugTextCharacterWidthPixels
	textImage := ebiten.NewImage(textWidthPixels, debugTextCharacterHeightPixels)
	ebitenutil.DebugPrintAt(textImage, text, 0, 0)
	drawOptions := &ebiten.DrawImageOptions{}
	drawOptions.GeoM.Scale(centerTextScale, centerTextScale)
	drawOptions.GeoM.Translate(float64(simulation.WorldWidthUnits-textWidthPixels*centerTextScale)/2, simulation.WorldHeightUnits/2-120)
	screen.DrawImage(textImage, drawOptions)
}

func drawCrosshair(screen *ebiten.Image) {
	cursorX, cursorY := ebiten.CursorPosition()
	x, y := float32(cursorX), float32(cursorY)
	vector.StrokeLine(screen, x-crosshairHalfSizeUnits, y, x+crosshairHalfSizeUnits, y, 1, textColor, false)
	vector.StrokeLine(screen, x, y-crosshairHalfSizeUnits, x, y+crosshairHalfSizeUnits, 1, textColor, false)
}
