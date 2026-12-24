package simulation

import "testing"

func TestArenaWallsAreMirrorSymmetric(t *testing.T) {
	for _, wall := range ArenaWalls {
		mirroredWall := Rectangle{
			Minimum: Vector{WorldWidthUnits - wall.Maximum.X, wall.Minimum.Y},
			Maximum: Vector{WorldWidthUnits - wall.Minimum.X, wall.Maximum.Y},
		}
		hasMirroredWall := false
		for _, otherWall := range ArenaWalls {
			if otherWall == mirroredWall {
				hasMirroredWall = true
			}
		}
		if !hasMirroredWall {
			t.Fatalf("no mirroredWall wall for %+v", wall)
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
	for _, spawnPosition := range SpawnPositions {
		for _, wall := range ArenaWalls {
			if wall.OverlapsCircle(spawnPosition, PlayerRadiusUnits) {
				t.Fatalf("spawn %+v overlaps wall %+v", spawnPosition, wall)
			}
		}
	}
}

func TestTickCountFromMillisecondsRoundsUp(t *testing.T) {
	expectedTickCountsByMilliseconds := map[int]int{3000: 90, 400: 12, 2000: 60, 5000: 150, 1: 1}
	for milliseconds, want := range expectedTickCountsByMilliseconds {
		if got := TickCountFromMilliseconds(milliseconds); got != want {
			t.Errorf("TickCountFromMilliseconds(%d) = %d, want %d", milliseconds, got, want)
		}
	}
	if got := MillisecondsFromTickCount(90); got != 3000 {
		t.Errorf("MillisecondsFromTickCount(90) = %d, want 3000", got)
	}
}
