package simulation

// MovePlayer advances a player one tick with wall sliding and arena bounds.
func MovePlayer(position Vector, movementFlags MovementFlags) Vector {
	var direction Vector
	if movementFlags&MovementFlagUp != 0 {
		direction.Y--
	}
	if movementFlags&MovementFlagDown != 0 {
		direction.Y++
	}
	if movementFlags&MovementFlagLeft != 0 {
		direction.X--
	}
	if movementFlags&MovementFlagRight != 0 {
		direction.X++
	}
	tickMovement := direction.NormalizeToUnitLength().ScaleByFactor(PlayerSpeedUnitsPerSecond * TickDurationSeconds)

	position.X += tickMovement.X
	for _, wall := range ArenaWalls {
		if !wall.OverlapsCircle(position, PlayerRadiusUnits) {
			continue
		}
		if tickMovement.X > 0 {
			position.X = wall.Minimum.X - PlayerRadiusUnits
		} else if tickMovement.X < 0 {
			position.X = wall.Maximum.X + PlayerRadiusUnits
		}
	}

	position.Y += tickMovement.Y
	for _, wall := range ArenaWalls {
		if !wall.OverlapsCircle(position, PlayerRadiusUnits) {
			continue
		}
		if tickMovement.Y > 0 {
			position.Y = wall.Minimum.Y - PlayerRadiusUnits
		} else if tickMovement.Y < 0 {
			position.Y = wall.Maximum.Y + PlayerRadiusUnits
		}
	}

	position.X = min(max(position.X, PlayerRadiusUnits), WorldWidthUnits-PlayerRadiusUnits)
	position.Y = min(max(position.Y, PlayerRadiusUnits), WorldHeightUnits-PlayerRadiusUnits)
	return position
}
