// Package simulation holds the pure, deterministic game rules shared by server and client.
package simulation

const (
	WorldWidthUnits  = 1280
	WorldHeightUnits = 720

	TickCountPerSecond                    = 30
	TickDurationSeconds           float32 = 1.0 / 30
	PlayerSlotCount                       = 2
	PlayerRadiusUnits                     = 20
	PlayerSpeedUnitsPerSecond             = 240
	ArrowSpeedUnitsPerSecond              = 720
	ArrowRadiusUnits                      = 4
	ArrowLifetimeMilliseconds             = 2000
	ArrowCooldownMilliseconds             = 400
	ArrowDamageHealthPointCount           = 20
	MaximumHealthPointCount               = 100
	CountdownDurationMilliseconds         = 3000
	RoundOverDurationMilliseconds         = 2000
	MatchOverDurationMilliseconds         = 5000
	RoundWinCountToWinMatch               = 3
	ArrowSubStepCountPerTick              = 4
)

// TickCountFromMilliseconds converts a duration to ticks, rounding up.
func TickCountFromMilliseconds(durationMilliseconds int) int {
	return (durationMilliseconds*TickCountPerSecond + 999) / 1000
}

// MillisecondsFromTickCount converts ticks to a duration in milliseconds.
func MillisecondsFromTickCount(tickCount int) int {
	return tickCount * 1000 / TickCountPerSecond
}
