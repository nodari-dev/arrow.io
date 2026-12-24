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
	step := direction.Normalize().Scale(PlayerSpeedUnitsPerSecond * TickDurationSeconds)

	position.X += step.X
	for _, wall := range ArenaWalls {
		if !wall.OverlapsCircle(position, PlayerRadiusUnits) {
			continue
		}
		if step.X > 0 {
			position.X = wall.Minimum.X - PlayerRadiusUnits
		} else if step.X < 0 {
			position.X = wall.Maximum.X + PlayerRadiusUnits
		}
	}

	position.Y += step.Y
	for _, wall := range ArenaWalls {
		if !wall.OverlapsCircle(position, PlayerRadiusUnits) {
			continue
		}
		if step.Y > 0 {
			position.Y = wall.Minimum.Y - PlayerRadiusUnits
		} else if step.Y < 0 {
			position.Y = wall.Maximum.Y + PlayerRadiusUnits
		}
	}

	position.X = min(max(position.X, PlayerRadiusUnits), WorldWidthUnits-PlayerRadiusUnits)
	position.Y = min(max(position.Y, PlayerRadiusUnits), WorldHeightUnits-PlayerRadiusUnits)
	return position
}
