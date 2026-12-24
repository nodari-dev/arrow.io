package simulation

import "testing"

var allPlayersPresent = [PlayerSlotCount]bool{true, true}

func advanceArrowsAgainstPlayersAtSpawn(arrows []ArrowState) AdvanceArrowsResult {
	return AdvanceArrows(arrows, SpawnPositions, allPlayersPresent)
}

func TestNewArrowSpawnsAtShooterEdgeAlongAim(t *testing.T) {
	arrow := NewArrow(1, 0, Vector{200, 600}, 0)
	assertVectorNear(t, arrow.Position, Vector{220, 600}, 0.001)
	assertVectorNear(t, arrow.Velocity, Vector{720, 0}, 0.001)
	if arrow.LifetimeRemainingTickCount != 60 {
		t.Fatalf("LifetimeRemainingTickCount = %d, want 60", arrow.LifetimeRemainingTickCount)
	}
	if arrow.ArrowID != 1 || arrow.OwnerSlot != 0 {
		t.Fatalf("unexpected identity: %+v", arrow)
	}
}

func TestAdvanceArrowsMovesOneTickOfDistance(t *testing.T) {
	arrow := NewArrow(1, 0, Vector{200, 600}, 0)
	advanceArrowsResult := advanceArrowsAgainstPlayersAtSpawn([]ArrowState{arrow})
	if len(advanceArrowsResult.RemainingArrows) != 1 {
		t.Fatalf("remaining = %d, want 1", len(advanceArrowsResult.RemainingArrows))
	}
	assertNear(t, advanceArrowsResult.RemainingArrows[0].Position.X, arrow.Position.X+24, 0.001)
	assertNear(t, advanceArrowsResult.RemainingArrows[0].Position.Y, arrow.Position.Y, 0.001)
	if advanceArrowsResult.RemainingArrows[0].LifetimeRemainingTickCount != 59 {
		t.Fatalf("lifetime = %d, want 59", advanceArrowsResult.RemainingArrows[0].LifetimeRemainingTickCount)
	}
}

func TestArrowHitsOpponentAndDisappears(t *testing.T) {
	arrow := NewArrow(1, 0, Vector{1120, 360}, 0)
	advanceArrowsResult := advanceArrowsAgainstPlayersAtSpawn([]ArrowState{arrow})
	if advanceArrowsResult.HitCountBySlot != [PlayerSlotCount]int{0, 1} {
		t.Fatalf("HitCountBySlot = %v, want [0 1]", advanceArrowsResult.HitCountBySlot)
	}
	if len(advanceArrowsResult.RemainingArrows) != 0 {
		t.Fatalf("remaining = %d, want 0", len(advanceArrowsResult.RemainingArrows))
	}
}

func TestFastArrowDoesNotTunnelThroughPlayer(t *testing.T) {
	// Grazing path: start and end of the tick are both outside the hit circle
	// (distance > 24), but the middle of the path is inside it.
	players := [PlayerSlotCount]Vector{{0, 0}, {500, 600}}
	arrow := ArrowState{ArrowID: 1, OwnerSlot: 0, Position: Vector{488, 622}, Velocity: Vector{720, 0}, LifetimeRemainingTickCount: 10}
	hitRadiusUnits := float32(PlayerRadiusUnits + ArrowRadiusUnits)
	if arrow.Position.SubtractVector(players[1]).LengthUnits() <= hitRadiusUnits ||
		arrow.Position.AddVector(Vector{24, 0}).SubtractVector(players[1]).LengthUnits() <= hitRadiusUnits {
		t.Fatal("test setup: endpoints must be outside hit circle")
	}
	advanceArrowsResult := AdvanceArrows([]ArrowState{arrow}, players, allPlayersPresent)
	if advanceArrowsResult.HitCountBySlot[1] != 1 || len(advanceArrowsResult.RemainingArrows) != 0 {
		t.Fatalf("expected hit, got %+v", advanceArrowsResult)
	}
}

func TestArrowNeverHitsItsOwner(t *testing.T) {
	arrow := ArrowState{ArrowID: 1, OwnerSlot: 0, Position: SpawnPositions[0], Velocity: Vector{720, 0}, LifetimeRemainingTickCount: 10}
	advanceArrowsResult := advanceArrowsAgainstPlayersAtSpawn([]ArrowState{arrow})
	if advanceArrowsResult.HitCountBySlot != [PlayerSlotCount]int{} {
		t.Fatalf("HitCountBySlot = %v, want zeros", advanceArrowsResult.HitCountBySlot)
	}
	if len(advanceArrowsResult.RemainingArrows) != 1 {
		t.Fatalf("remaining = %d, want 1", len(advanceArrowsResult.RemainingArrows))
	}
}

func TestArrowIgnoresAbsentPlayer(t *testing.T) {
	arrow := NewArrow(1, 0, Vector{1120, 360}, 0)
	advanceArrowsResult := AdvanceArrows([]ArrowState{arrow}, SpawnPositions, [PlayerSlotCount]bool{true, false})
	if advanceArrowsResult.HitCountBySlot != [PlayerSlotCount]int{} {
		t.Fatalf("HitCountBySlot = %v, want zeros", advanceArrowsResult.HitCountBySlot)
	}
	if len(advanceArrowsResult.RemainingArrows) != 1 {
		t.Fatalf("remaining = %d, want 1", len(advanceArrowsResult.RemainingArrows))
	}
}

func TestArrowIsDestroyedByWall(t *testing.T) {
	wall := ArenaWalls[0]
	arrow := ArrowState{ArrowID: 1, OwnerSlot: 0, Position: Vector{wall.Minimum.X - 30, 360}, Velocity: Vector{720, 0}, LifetimeRemainingTickCount: 60}
	arrows := []ArrowState{arrow}
	for tickIndex := 0; tickIndex < 5 && len(arrows) > 0; tickIndex++ {
		arrows = advanceArrowsAgainstPlayersAtSpawn(arrows).RemainingArrows
		for _, remainingArrow := range arrows {
			if remainingArrow.Position.X+ArrowRadiusUnits > wall.Minimum.X {
				t.Fatalf("arrow entered wall: %+v", remainingArrow)
			}
		}
	}
	if len(arrows) != 0 {
		t.Fatalf("arrow survived wall: %+v", arrows)
	}
}

func TestArrowSpawnedInsideWallIsDestroyed(t *testing.T) {
	wall := ArenaWalls[0]
	shooterPosition := Vector{wall.Minimum.X - PlayerRadiusUnits, 360}
	arrows := []ArrowState{NewArrow(1, 0, shooterPosition, 0)}
	for tickIndex := 0; tickIndex < 5; tickIndex++ {
		advanceArrowsResult := advanceArrowsAgainstPlayersAtSpawn(arrows)
		if advanceArrowsResult.HitCountBySlot != [PlayerSlotCount]int{} {
			t.Fatalf("unexpected hits: %v", advanceArrowsResult.HitCountBySlot)
		}
		arrows = advanceArrowsResult.RemainingArrows
		if len(arrows) != 0 {
			t.Fatalf("tick %d: arrow survived: %+v", tickIndex, arrows)
		}
	}
}

func TestArrowLeavingArenaIsRemoved(t *testing.T) {
	arrow := ArrowState{ArrowID: 1, OwnerSlot: 0, Position: Vector{1270, 100}, Velocity: Vector{720, 0}, LifetimeRemainingTickCount: 60}
	advanceArrowsResult := advanceArrowsAgainstPlayersAtSpawn([]ArrowState{arrow})
	if len(advanceArrowsResult.RemainingArrows) != 0 {
		t.Fatalf("remaining = %d, want 0", len(advanceArrowsResult.RemainingArrows))
	}
}

func TestArrowExpiresAfterLifetime(t *testing.T) {
	newArrow := func(lifetimeRemainingTickCount int) ArrowState {
		return ArrowState{ArrowID: 1, OwnerSlot: 0, Position: Vector{100, 100}, Velocity: Vector{720, 0}, LifetimeRemainingTickCount: lifetimeRemainingTickCount}
	}
	advanceArrowsResult := advanceArrowsAgainstPlayersAtSpawn([]ArrowState{newArrow(2)})
	if len(advanceArrowsResult.RemainingArrows) != 1 || advanceArrowsResult.RemainingArrows[0].LifetimeRemainingTickCount != 1 {
		t.Fatalf("lifetime 2 should survive with 1 left: %+v", advanceArrowsResult.RemainingArrows)
	}
	advanceArrowsResult = advanceArrowsAgainstPlayersAtSpawn([]ArrowState{newArrow(1)})
	if len(advanceArrowsResult.RemainingArrows) != 0 {
		t.Fatalf("lifetime 1 should expire: %+v", advanceArrowsResult.RemainingArrows)
	}
}
