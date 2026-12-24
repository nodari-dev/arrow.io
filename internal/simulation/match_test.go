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
	for slot, playerState := range matchState.Players {
		if playerState.Position != SpawnPositions[slot] || playerState.HealthPointCount != 100 {
			t.Errorf("slot %d not at spawn with full health: %+v", slot, playerState)
		}
	}
}

func TestAddPlayerOnPresentSlotLeavesStateUnchanged(t *testing.T) {
	matchState := AddPlayer(NewMatchState(), 0)
	matchState.Players[0].Position = Vector{300, 200}
	matchStateAfterAdd := AddPlayer(matchState, 0)
	if matchStateAfterAdd.Players[0].Position != (Vector{300, 200}) {
		t.Fatalf("state changed: %+v", matchStateAfterAdd.Players[0])
	}
}

func TestRemovePlayerOnAbsentSlotLeavesStateUnchanged(t *testing.T) {
	matchState := AddPlayer(NewMatchState(), 0)
	matchStateAfterRemoval := RemovePlayer(matchState, 1)
	if !matchStateAfterRemoval.Players[0].IsPresent || matchStateAfterRemoval.Phase != PhaseWaiting {
		t.Fatalf("state changed: %+v", matchStateAfterRemoval)
	}
}

func TestRemovePlayerMidRoundResetsMatch(t *testing.T) {
	matchState := newRoundMatchState(Vector{200, 100}, Vector{900, 600})
	matchState.Players[0].RoundWinCount = 2
	matchState.Arrows = []ArrowState{NewArrow(0, 0, Vector{200, 100}, 0)}
	matchState.LastRoundWinnerSlot = 0
	matchState.Phase = PhaseRoundOver
	matchState.Players[0].HealthPointCount = 0
	matchState.Players[0].FireCooldownRemainingTickCount = 5

	matchStateAfterRemoval := RemovePlayer(matchState, 1)
	if matchStateAfterRemoval.Phase != PhaseWaiting || len(matchStateAfterRemoval.Arrows) != 0 {
		t.Fatalf("phase %d arrows %d, want Waiting and no arrows", matchStateAfterRemoval.Phase, len(matchStateAfterRemoval.Arrows))
	}
	if matchStateAfterRemoval.Players[1].IsPresent || !matchStateAfterRemoval.Players[0].IsPresent {
		t.Fatal("wrong presence after removal")
	}
	if matchStateAfterRemoval.Players[0].RoundWinCount != 0 || matchStateAfterRemoval.Players[1].RoundWinCount != 0 {
		t.Fatal("round wins not reset")
	}
	if matchStateAfterRemoval.Players[0].Position != (Vector{200, 100}) {
		t.Fatalf("remaining player moved: %+v", matchStateAfterRemoval.Players[0].Position)
	}
	if matchStateAfterRemoval.Players[0].HealthPointCount != MaximumHealthPointCount || matchStateAfterRemoval.Players[0].FireCooldownRemainingTickCount != 0 {
		t.Fatalf("remaining player not restored: %+v", matchStateAfterRemoval.Players[0])
	}
	if matchStateAfterRemoval.LastRoundWinnerSlot != -1 || matchStateAfterRemoval.MatchWinnerSlot != -1 {
		t.Fatal("winners not reset")
	}
}
