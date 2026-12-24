package simulation

type MovementFlags uint8

const (
	MovementFlagUp    MovementFlags = 1
	MovementFlagDown  MovementFlags = 2
	MovementFlagLeft  MovementFlags = 4
	MovementFlagRight MovementFlags = 8
	MovementFlagMask  MovementFlags = 15
)

type PlayerInput struct {
	SequenceNumber  uint32
	MovementFlags   MovementFlags
	AimAngleRadians float32
	IsFireHeld      bool
}
