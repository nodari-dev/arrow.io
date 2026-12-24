package simulation

import (
	"math"
	"testing"
)

func assertNear(t *testing.T, got, want, toleranceUnits float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > float64(toleranceUnits) {
		t.Fatalf("got %v, want %v (tolerance %v)", got, want, toleranceUnits)
	}
}

func assertVectorNear(t *testing.T, got, want Vector, toleranceUnits float32) {
	t.Helper()
	assertNear(t, got.X, want.X, toleranceUnits)
	assertNear(t, got.Y, want.Y, toleranceUnits)
}

func TestMovePlayerRightMovesOneTickOfDistance(t *testing.T) {
	got := MovePlayer(Vector{640, 600}, MovementFlagRight)
	assertVectorNear(t, got, Vector{648, 600}, 0.001)
}

func TestMovePlayerDiagonalIsNotFaster(t *testing.T) {
	got := MovePlayer(Vector{640, 600}, MovementFlagRight|MovementFlagDown)
	assertNear(t, got.Subtract(Vector{640, 600}).LengthUnits(), 8, 0.001)
}

func TestMovePlayerOppositeKeysCancel(t *testing.T) {
	start := Vector{640, 600}
	got := MovePlayer(start, MovementFlagLeft|MovementFlagRight)
	assertVectorNear(t, got, start, 0.0001)
	got = MovePlayer(start, MovementFlagUp|MovementFlagDown)
	assertVectorNear(t, got, start, 0.0001)
}

func TestMovePlayerStopsAtArenaBounds(t *testing.T) {
	got := MovePlayer(Vector{25, 360}, MovementFlagLeft)
	assertNear(t, got.X, PlayerRadiusUnits, 0.0001)
}

func TestMovePlayerSlidesAlongWall(t *testing.T) {
	wall := ArenaWalls[0]
	start := Vector{wall.Minimum.X - PlayerRadiusUnits, wall.Minimum.Y + 20}
	got := MovePlayer(start, MovementFlagRight|MovementFlagDown)
	if got.X > wall.Minimum.X-PlayerRadiusUnits+0.0001 {
		t.Fatalf("player entered wall: X = %v", got.X)
	}
	assertNear(t, got.Y-start.Y, 8/float32(math.Sqrt2), 0.001)
}
