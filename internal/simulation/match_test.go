package simulation

import "testing"

func TestIsMovementAllowedOnlyInWaitingAndRound(t *testing.T) {
	allowedByPhase := map[Phase]bool{
		PhaseWaiting: true, PhaseCountdown: false, PhaseRound: true, PhaseRoundOver: false, PhaseMatchOver: false,
	}
	for phase, want := range allowedByPhase {
		if got := IsMovementAllowed(phase); got != want {
			t.Errorf("IsMovementAllowed(%d) = %v, want %v", phase, got, want)
		}
	}
}

func TestNewMatchStateIsWaitingWithNobodyPresent(t *testing.T) {
	matchState := NewMatchState()
	if matchState.Phase != PhaseWaiting || matchState.LastRoundWinnerSlot != -1 || matchState.MatchWinnerSlot != -1 {
		t.Fatalf("unexpected new state: %+v", matchState)
	}
	if matchState.Players[0].IsPresent || matchState.Players[1].IsPresent {
		t.Fatal("nobody should be present")
	}
}

func TestAddFirstPlayerStaysWaitingAtSpawn(t *testing.T) {
	matchState := AddPlayer(NewMatchState(), 1)
	if matchState.Phase != PhaseWaiting || !matchState.Players[1].IsPresent {
		t.Fatalf("unexpected state: %+v", matchState)
	}
	if matchState.Players[1].Position != SpawnPositions[1] || matchState.Players[1].HealthPointCount != MaximumHealthPointCount {
		t.Fatalf("player not at spawn with full health: %+v", matchState.Players[1])
	}
}

func TestAddSecondPlayerStartsCountdown(t *testing.T) {
	matchState := AddPlayer(AddPlayer(NewMatchState(), 0), 1)
	if matchState.Phase != PhaseCountdown {
		t.Fatalf("Phase = %d, want Countdown", matchState.Phase)
	}
	if matchState.PhaseRemainingTickCount != 90 {
		t.Fatalf("PhaseRemainingTickCount = %d, want 90", matchState.PhaseRemainingTickCount)
	}
	for slot, player := range matchState.Players {
		if player.Position != SpawnPositions[slot] || player.HealthPointCount != 100 {
			t.Errorf("slot %d not at spawn with full health: %+v", slot, player)
		}
	}
}

func TestAddPlayerOnPresentSlotLeavesStateUnchanged(t *testing.T) {
	matchState := AddPlayer(NewMatchState(), 0)
	matchState.Players[0].Position = Vector{300, 200}
	after := AddPlayer(matchState, 0)
	if after.Players[0].Position != (Vector{300, 200}) {
		t.Fatalf("state changed: %+v", after.Players[0])
	}
}

func TestRemovePlayerOnAbsentSlotLeavesStateUnchanged(t *testing.T) {
	matchState := AddPlayer(NewMatchState(), 0)
	after := RemovePlayer(matchState, 1)
	if !after.Players[0].IsPresent || after.Phase != PhaseWaiting {
		t.Fatalf("state changed: %+v", after)
	}
}

func TestRemovePlayerMidRoundResetsMatch(t *testing.T) {
	matchState := newRoundMatchState(Vector{200, 100}, Vector{900, 600})
	matchState.Players[0].RoundWinCount = 2
	matchState.Arrows = []ArrowState{NewArrow(0, 0, Vector{200, 100}, 0)}
	matchState.LastRoundWinnerSlot = 0

	after := RemovePlayer(matchState, 1)
	if after.Phase != PhaseWaiting || len(after.Arrows) != 0 {
		t.Fatalf("phase %d arrows %d, want Waiting and no arrows", after.Phase, len(after.Arrows))
	}
	if after.Players[1].IsPresent || !after.Players[0].IsPresent {
		t.Fatal("wrong presence after removal")
	}
	if after.Players[0].RoundWinCount != 0 || after.Players[1].RoundWinCount != 0 {
		t.Fatal("round wins not reset")
	}
	if after.Players[0].Position != (Vector{200, 100}) {
		t.Fatalf("remaining player moved: %+v", after.Players[0].Position)
	}
	if after.LastRoundWinnerSlot != -1 || after.MatchWinnerSlot != -1 {
		t.Fatal("winners not reset")
	}
}
