package simulation

import "testing"

func TestArenaWallsAreMirrorSymmetric(t *testing.T) {
	for _, wall := range ArenaWalls {
		mirrored := Rectangle{
			Minimum: Vector{WorldWidthUnits - wall.Maximum.X, wall.Minimum.Y},
			Maximum: Vector{WorldWidthUnits - wall.Minimum.X, wall.Maximum.Y},
		}
		found := false
		for _, other := range ArenaWalls {
			if other == mirrored {
				found = true
			}
		}
		if !found {
			t.Fatalf("no mirrored wall for %+v", wall)
		}
	}
}

func TestArenaWallsAreThickEnoughToStopArrows(t *testing.T) {
	for _, wall := range ArenaWalls {
		if wall.Maximum.X-wall.Minimum.X < 40 || wall.Maximum.Y-wall.Minimum.Y < 40 {
			t.Fatalf("wall too thin: %+v", wall)
		}
	}
}

func TestSpawnPositionsAreClearOfWalls(t *testing.T) {
	for _, spawn := range SpawnPositions {
		for _, wall := range ArenaWalls {
			if wall.OverlapsCircle(spawn, PlayerRadiusUnits) {
				t.Fatalf("spawn %+v overlaps wall %+v", spawn, wall)
			}
		}
	}
}

func TestTickCountFromMillisecondsRoundsUp(t *testing.T) {
	cases := map[int]int{3000: 90, 400: 12, 2000: 60, 5000: 150, 1: 1}
	for milliseconds, want := range cases {
		if got := TickCountFromMilliseconds(milliseconds); got != want {
			t.Errorf("TickCountFromMilliseconds(%d) = %d, want %d", milliseconds, got, want)
		}
	}
	if got := MillisecondsFromTickCount(90); got != 3000 {
		t.Errorf("MillisecondsFromTickCount(90) = %d, want 3000", got)
	}
}
