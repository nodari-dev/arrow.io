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
	centerTextScaleFactor          = 3
	centerTextTopUnits             = simulation.WorldHeightUnits/2 - 120
	scoreTextScaleFactor           = 2
	scoreTextTopUnits              = 12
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
func (game *game) Draw(screenImage *ebiten.Image) {
	screenImage.Fill(backgroundColor)
	drawArena(screenImage)

	latestSnapshotMessage, hasSnapshot := game.snapshotBuffer.LatestSnapshot()
	if interpolatedView, hasView := game.snapshotBuffer.InterpolateView(time.Now()); hasView && game.connectionState.HasWelcome {
		game.drawPlayers(screenImage, latestSnapshotMessage.Players, interpolatedView)
		drawArrows(screenImage, interpolatedView)
		ownRoundWinCount := latestSnapshotMessage.Players[game.playerSlot].RoundWinCount
		opponentRoundWinCount := latestSnapshotMessage.Players[1-game.playerSlot].RoundWinCount
		scoreText := fmt.Sprintf("%d : %d", ownRoundWinCount, opponentRoundWinCount)
		drawScaledTextCentered(screenImage, game.scoreTextImageCache.getOrRenderTextImage(scoreText), scoreTextScaleFactor, scoreTextTopUnits)
	}
	if centerText := clientstatus.CenterText(game.connectionState, game.playerSlot, latestSnapshotMessage, hasSnapshot); centerText != "" {
		drawScaledTextCentered(screenImage, game.centerTextImageCache.getOrRenderTextImage(centerText), centerTextScaleFactor, centerTextTopUnits)
	}
	drawCrosshair(screenImage)
	if game.isDebugOverlayVisible {
		game.drawDebugOverlay(screenImage)
	}
}

func drawArena(screenImage *ebiten.Image) {
	vector.DrawFilledRect(screenImage, 0, 0, simulation.WorldWidthUnits, boundaryThicknessUnits, boundaryColor, false)
	vector.DrawFilledRect(screenImage, 0, simulation.WorldHeightUnits-boundaryThicknessUnits, simulation.WorldWidthUnits, boundaryThicknessUnits, boundaryColor, false)
	vector.DrawFilledRect(screenImage, 0, 0, boundaryThicknessUnits, simulation.WorldHeightUnits, boundaryColor, false)
	vector.DrawFilledRect(screenImage, simulation.WorldWidthUnits-boundaryThicknessUnits, 0, boundaryThicknessUnits, simulation.WorldHeightUnits, boundaryColor, false)
	for _, wall := range simulation.ArenaWalls {
		vector.DrawFilledRect(screenImage, wall.Minimum.X, wall.Minimum.Y, wall.Maximum.X-wall.Minimum.X, wall.Maximum.Y-wall.Minimum.Y, wallColor, false)
	}
}

func (game *game) drawPlayers(screenImage *ebiten.Image, snapshotPlayers [simulation.PlayerSlotCount]protocol.SnapshotPlayer, interpolatedView client.InterpolatedView) {
	ownSlot := game.playerSlot
	opponentSlot := 1 - ownSlot

	ownPosition := game.movementPredictor.DisplayedPosition(game.tickFraction())
	drawPlayer(screenImage, ownPosition, game.aimAngleRadians, snapshotPlayers[ownSlot].HealthPointCount, ownColor)
	if snapshotPlayers[opponentSlot].IsPresent {
		drawPlayer(screenImage, interpolatedView.PlayerPositions[opponentSlot], interpolatedView.PlayerAimAngleRadians[opponentSlot], interpolatedView.PlayerHealthPointCounts[opponentSlot], opponentColor)
	}
}

func drawPlayer(screenImage *ebiten.Image, position simulation.Vector, aimAngleRadians float32, healthPointCount uint8, playerColor color.Color) {
	vector.DrawFilledCircle(screenImage, position.X, position.Y, simulation.PlayerRadiusUnits, playerColor, true)
	aimEnd := position.AddVector(simulation.VectorFromAngle(aimAngleRadians).ScaleByFactor(simulation.PlayerRadiusUnits + aimLineLengthUnits))
	vector.StrokeLine(screenImage, position.X, position.Y, aimEnd.X, aimEnd.Y, 2, textColor, true)

	healthBarLeftUnits := position.X - healthBarWidthUnits/2
	healthBarTopUnits := position.Y - simulation.PlayerRadiusUnits - healthBarOffsetUnits
	healthFraction := float32(healthPointCount) / simulation.MaximumHealthPointCount
	vector.DrawFilledRect(screenImage, healthBarLeftUnits, healthBarTopUnits, healthBarWidthUnits, healthBarHeightUnits, healthBackColor, false)
	vector.DrawFilledRect(screenImage, healthBarLeftUnits, healthBarTopUnits, healthBarWidthUnits*healthFraction, healthBarHeightUnits, healthColor, false)
}

func drawArrows(screenImage *ebiten.Image, interpolatedView client.InterpolatedView) {
	for _, arrow := range interpolatedView.Arrows {
		tail := arrow.Position.SubtractVector(arrow.Velocity.NormalizeToUnitLength().ScaleByFactor(arrowLineLengthUnits))
		vector.StrokeLine(screenImage, tail.X, tail.Y, arrow.Position.X, arrow.Position.Y, 3, arrowColor, true)
	}
}

// textImageCache holds one rendered line of debug-font text; the image is rebuilt only when the text changes.
type textImageCache struct {
	cachedTextImage *ebiten.Image
	cachedText      string
}

func (textImageCache *textImageCache) getOrRenderTextImage(text string) *ebiten.Image {
	if textImageCache.cachedTextImage == nil || text != textImageCache.cachedText {
		textWidthPixels := len([]rune(text)) * debugTextCharacterWidthPixels
		textImageCache.cachedTextImage = ebiten.NewImage(max(textWidthPixels, 1), debugTextCharacterHeightPixels)
		ebitenutil.DebugPrintAt(textImageCache.cachedTextImage, text, 0, 0)
		textImageCache.cachedText = text
	}
	return textImageCache.cachedTextImage
}

// drawScaledTextCentered draws a text image scaled up and centred horizontally on the screen.
func drawScaledTextCentered(screenImage *ebiten.Image, textImage *ebiten.Image, scaleFactor int, topUnits float64) {
	textWidthPixels := textImage.Bounds().Dx()
	drawImageOptions := &ebiten.DrawImageOptions{}
	drawImageOptions.GeoM.Scale(float64(scaleFactor), float64(scaleFactor))
	drawImageOptions.GeoM.Translate(float64(simulation.WorldWidthUnits-textWidthPixels*scaleFactor)/2, topUnits)
	screenImage.DrawImage(textImage, drawImageOptions)
}

func drawCrosshair(screenImage *ebiten.Image) {
	cursorXUnits, cursorYUnits := ebiten.CursorPosition()
	crosshairXUnits, crosshairYUnits := float32(cursorXUnits), float32(cursorYUnits)
	vector.StrokeLine(screenImage, crosshairXUnits-crosshairHalfSizeUnits, crosshairYUnits, crosshairXUnits+crosshairHalfSizeUnits, crosshairYUnits, 1, textColor, false)
	vector.StrokeLine(screenImage, crosshairXUnits, crosshairYUnits-crosshairHalfSizeUnits, crosshairXUnits, crosshairYUnits+crosshairHalfSizeUnits, 1, textColor, false)
}
