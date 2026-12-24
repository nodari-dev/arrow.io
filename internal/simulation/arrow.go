package simulation

// ArrowState is one arrow in flight. Velocity is in units per second.
type ArrowState struct {
	ArrowID                    uint32
	OwnerSlot                  uint8
	Position                   Vector
	Velocity                   Vector
	LifetimeRemainingTickCount int
}

// AdvanceArrowsResult is the outcome of advancing arrows one tick.
type AdvanceArrowsResult struct {
	RemainingArrows []ArrowState
	HitCountBySlot  [PlayerSlotCount]int
}

// NewArrow spawns an arrow at the shooter's edge, flying along the aim angle.
func NewArrow(arrowID uint32, ownerSlot uint8, shooterPosition Vector, aimAngleRadians float32) ArrowState {
	direction := VectorFromAngle(aimAngleRadians)
	return ArrowState{
		ArrowID:                    arrowID,
		OwnerSlot:                  ownerSlot,
		Position:                   shooterPosition.AddVector(direction.ScaleByFactor(PlayerRadiusUnits)),
		Velocity:                   direction.ScaleByFactor(ArrowSpeedUnitsPerSecond),
		LifetimeRemainingTickCount: TickCountFromMilliseconds(ArrowLifetimeMilliseconds),
	}
}

// AdvanceArrows moves every arrow one tick in sub-steps shorter than an arrow
// diameter, removing arrows that hit a wall, leave the arena, hit a present
// non-owner player or run out of lifetime.
func AdvanceArrows(arrows []ArrowState, playerPositions [PlayerSlotCount]Vector, isPlayerPresentBySlot [PlayerSlotCount]bool) AdvanceArrowsResult {
	var result AdvanceArrowsResult
	for _, arrow := range arrows {
		subStepOffset := arrow.Velocity.ScaleByFactor(TickDurationSeconds / ArrowSubStepCountPerTick)
		isRemoved := false
		// Sub-step 0 checks the spawn position so an arrow born in a wall dies at once.
		for subStepIndex := 0; subStepIndex <= ArrowSubStepCountPerTick && !isRemoved; subStepIndex++ {
			if subStepIndex > 0 {
				arrow.Position = arrow.Position.AddVector(subStepOffset)
			}
			hitSlot, isDestroyed := resolveArrowCollision(arrow, playerPositions, isPlayerPresentBySlot)
			if hitSlot >= 0 {
				result.HitCountBySlot[hitSlot]++
			}
			isRemoved = isDestroyed
		}
		if isRemoved {
			continue
		}
		arrow.LifetimeRemainingTickCount--
		if arrow.LifetimeRemainingTickCount > 0 {
			result.RemainingArrows = append(result.RemainingArrows, arrow)
		}
	}
	return result
}

// resolveArrowCollision reports whether the arrow is destroyed at its current
// position and which player slot it hit, or -1 when it hit no player.
func resolveArrowCollision(arrow ArrowState, playerPositions [PlayerSlotCount]Vector, isPlayerPresentBySlot [PlayerSlotCount]bool) (hitSlot int, isDestroyed bool) {
	for _, wall := range ArenaWalls {
		if wall.OverlapsCircle(arrow.Position, ArrowRadiusUnits) {
			return -1, true
		}
	}
	if arrow.Position.X < 0 || arrow.Position.X > WorldWidthUnits ||
		arrow.Position.Y < 0 || arrow.Position.Y > WorldHeightUnits {
		return -1, true
	}
	const hitRadiusUnits = PlayerRadiusUnits + ArrowRadiusUnits
	for slot := range PlayerSlotCount {
		if !isPlayerPresentBySlot[slot] || slot == int(arrow.OwnerSlot) {
			continue
		}
		if arrow.Position.SubtractVector(playerPositions[slot]).LengthUnits() < hitRadiusUnits {
			return slot, true
		}
	}
	return -1, false
}
