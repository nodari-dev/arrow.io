package simulation

import (
	"slices"
	"testing"
)

// newRoundMatchState builds a match in PhaseRound with both players present at the given positions.
func newRoundMatchState(firstPosition, secondPosition Vector) MatchState {
	matchState := AddPlayer(AddPlayer(NewMatchState(), 0), 1)
	matchState.Phase = PhaseRound
	matchState.PhaseRemainingTickCount = 0
	matchState.Players[0].Position = firstPosition
	matchState.Players[1].Position = secondPosition
	return matchState
}

func newPlayerInputsBySlot(playerSlot int, playerInputs ...PlayerInput) [PlayerSlotCount][]PlayerInput {
	var playerInputsBySlot [PlayerSlotCount][]PlayerInput
	playerInputsBySlot[playerSlot] = playerInputs
	return playerInputsBySlot
}

func stepMatchWithoutInputs(matchState MatchState, tickCount int) MatchState {
	for range tickCount {
		matchState = StepMatch(matchState, [PlayerSlotCount][]PlayerInput{})
	}
	return matchState
}

// arrowHeadingForSecondPlayer returns an arrow of the first player that hits the second player on the next step.
func arrowHeadingForSecondPlayer(matchState MatchState, arrowID uint32) ArrowState {
	arrow := NewArrow(arrowID, 0, matchState.Players[0].Position, 0)
	arrow.Position = matchState.Players[1].Position.AddVector(Vector{-10, 0})
	return arrow
}

var fireInput = PlayerInput{IsFireHeld: true}

func TestWaitingPlayerCanMoveButNotFire(t *testing.T) {
	matchState := AddPlayer(NewMatchState(), 0)
	matchState = StepMatch(matchState, newPlayerInputsBySlot(0, PlayerInput{MovementFlags: MovementFlagRight, IsFireHeld: true}))
	assertNear(t, matchState.Players[0].Position.X, SpawnPositions[0].X+8, 0.001)
	if len(matchState.Arrows) != 0 {
		t.Fatalf("arrows = %d, want 0", len(matchState.Arrows))
	}
	if matchState.TickNumber != 1 {
		t.Fatalf("TickNumber = %d, want 1", matchState.TickNumber)
	}
}

func TestWaitingIgnoresInputForAbsentSlot(t *testing.T) {
	matchState := AddPlayer(NewMatchState(), 0)
	matchState = StepMatch(matchState, newPlayerInputsBySlot(1, PlayerInput{MovementFlags: MovementFlagLeft}))
	if matchState.Players[1].Position != (Vector{}) || matchState.Players[1].IsPresent {
		t.Fatalf("absent slot changed: %+v", matchState.Players[1])
	}
}

func TestCountdownBlocksMovementAndFire(t *testing.T) {
	matchState := AddPlayer(AddPlayer(NewMatchState(), 0), 1)
	matchState = StepMatch(matchState, newPlayerInputsBySlot(0, PlayerInput{MovementFlags: MovementFlagRight, IsFireHeld: true}))
	if matchState.Players[0].Position != SpawnPositions[0] || len(matchState.Arrows) != 0 {
		t.Fatalf("countdown allowed action: %+v", matchState.Players[0])
	}
	if matchState.PhaseRemainingTickCount != 89 {
		t.Fatalf("PhaseRemainingTickCount = %d, want 89", matchState.PhaseRemainingTickCount)
	}
}

func TestCountdownEndsIntoRound(t *testing.T) {
	matchState := AddPlayer(AddPlayer(NewMatchState(), 0), 1)
	matchState = stepMatchWithoutInputs(matchState, 89)
	if matchState.Phase != PhaseCountdown {
		t.Fatalf("Phase after 89 = %d, want Countdown", matchState.Phase)
	}
	matchState = stepMatchWithoutInputs(matchState, 1)
	if matchState.Phase != PhaseRound {
		t.Fatalf("Phase after 90 = %d, want Round", matchState.Phase)
	}
}

func TestRoundFireRespectsCooldown(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	for range 13 {
		matchState = StepMatch(matchState, newPlayerInputsBySlot(0, fireInput))
	}
	if matchState.NextArrowID != 2 {
		t.Fatalf("arrows spawned = %d, want 2", matchState.NextArrowID)
	}
}

func TestFireWhileMovingAndStanding(t *testing.T) {
	for name, movementFlags := range map[string]MovementFlags{"moving": MovementFlagDown, "standing": 0} {
		t.Run(name, func(t *testing.T) {
			matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
			matchState = StepMatch(matchState, newPlayerInputsBySlot(0, PlayerInput{MovementFlags: movementFlags, IsFireHeld: true}))
			if matchState.NextArrowID != 1 || len(matchState.Arrows) != 1 {
				t.Fatalf("spawned %d, in flight %d, want 1 and 1", matchState.NextArrowID, len(matchState.Arrows))
			}
		})
	}
}

func TestArrowHitDealsDamage(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	matchState.Arrows = []ArrowState{arrowHeadingForSecondPlayer(matchState, 0)}
	matchState = StepMatch(matchState, [PlayerSlotCount][]PlayerInput{})
	if matchState.Players[1].HealthPointCount != 80 {
		t.Fatalf("health = %d, want 80", matchState.Players[1].HealthPointCount)
	}
	if matchState.Phase != PhaseRound {
		t.Fatalf("Phase = %d, want Round", matchState.Phase)
	}
}

func TestFifthHitWinsRound(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	matchState.Players[1].HealthPointCount = 20
	matchState.Arrows = []ArrowState{arrowHeadingForSecondPlayer(matchState, 0)}
	matchState = StepMatch(matchState, [PlayerSlotCount][]PlayerInput{})
	if matchState.Phase != PhaseRoundOver || matchState.LastRoundWinnerSlot != 0 {
		t.Fatalf("Phase %d winner %d, want RoundOver and 0", matchState.Phase, matchState.LastRoundWinnerSlot)
	}
	if matchState.Players[0].RoundWinCount != 1 || matchState.PhaseRemainingTickCount != 60 {
		t.Fatalf("wins %d remaining %d, want 1 and 60", matchState.Players[0].RoundWinCount, matchState.PhaseRemainingTickCount)
	}
	if matchState.Players[1].HealthPointCount != 0 {
		t.Fatal("end-of-round health must be kept")
	}
}

func TestSameTickDeathIsDraw(t *testing.T) {
	matchState := newRoundMatchState(Vector{500, 100}, Vector{600, 100})
	matchState.Players[0].HealthPointCount = 20
	matchState.Players[1].HealthPointCount = 20
	firstPlayerArrow := NewArrow(0, 1, matchState.Players[0].Position, 0)
	firstPlayerArrow.Position = matchState.Players[0].Position.AddVector(Vector{10, 0})
	secondPlayerArrow := NewArrow(1, 0, matchState.Players[1].Position, 0)
	secondPlayerArrow.Position = matchState.Players[1].Position.AddVector(Vector{-10, 0})
	matchState.Arrows = []ArrowState{firstPlayerArrow, secondPlayerArrow}
	matchState = StepMatch(matchState, [PlayerSlotCount][]PlayerInput{})
	if matchState.Phase != PhaseRoundOver || matchState.LastRoundWinnerSlot != -1 {
		t.Fatalf("Phase %d winner %d, want RoundOver and -1", matchState.Phase, matchState.LastRoundWinnerSlot)
	}
	if matchState.Players[0].RoundWinCount != 0 || matchState.Players[1].RoundWinCount != 0 {
		t.Fatal("draw must not count a round win")
	}
}

func TestRoundOverLeadsToCountdown(t *testing.T) {
	matchState := newRoundMatchState(Vector{500, 100}, Vector{600, 100})
	matchState.Players[1].HealthPointCount = 0
	matchState.Phase = PhaseRoundOver
	matchState.PhaseRemainingTickCount = 60
	matchState.Arrows = []ArrowState{NewArrow(0, 0, Vector{500, 100}, 0)}
	matchState = stepMatchWithoutInputs(matchState, 60)
	if matchState.Phase != PhaseCountdown || matchState.PhaseRemainingTickCount != 90 {
		t.Fatalf("Phase %d remaining %d, want Countdown and 90", matchState.Phase, matchState.PhaseRemainingTickCount)
	}
	for slot, playerState := range matchState.Players {
		if playerState.Position != SpawnPositions[slot] || playerState.HealthPointCount != 100 {
			t.Errorf("slot %d not reset: %+v", slot, playerState)
		}
	}
	if len(matchState.Arrows) != 0 {
		t.Fatal("arrows not cleared")
	}
}

func TestThirdRoundWinEndsMatch(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	matchState.Players[0].RoundWinCount = 2
	matchState.Players[1].HealthPointCount = 20
	matchState.Arrows = []ArrowState{arrowHeadingForSecondPlayer(matchState, 0)}
	matchState = StepMatch(matchState, [PlayerSlotCount][]PlayerInput{})
	if matchState.Phase != PhaseMatchOver || matchState.MatchWinnerSlot != 0 || matchState.PhaseRemainingTickCount != 150 {
		t.Fatalf("Phase %d winner %d remaining %d, want MatchOver, 0, 150",
			matchState.Phase, matchState.MatchWinnerSlot, matchState.PhaseRemainingTickCount)
	}
}

func TestMatchOverRestartsWithZeroRoundWins(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	matchState.Players[0].RoundWinCount = 3
	matchState.Phase = PhaseMatchOver
	matchState.PhaseRemainingTickCount = 150
	matchState.MatchWinnerSlot = 0
	matchState.LastRoundWinnerSlot = 0
	matchState = stepMatchWithoutInputs(matchState, 150)
	if matchState.Phase != PhaseCountdown {
		t.Fatalf("Phase = %d, want Countdown", matchState.Phase)
	}
	if matchState.Players[0].RoundWinCount != 0 || matchState.Players[1].RoundWinCount != 0 {
		t.Fatal("round wins not reset")
	}
	if matchState.MatchWinnerSlot != -1 || matchState.LastRoundWinnerSlot != -1 {
		t.Fatal("winners not reset")
	}
}

func TestStepMatchAppliesEveryQueuedInput(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	rightPlayerInput := PlayerInput{MovementFlags: MovementFlagRight}
	matchState = StepMatch(matchState, newPlayerInputsBySlot(0, rightPlayerInput, rightPlayerInput))
	assertNear(t, matchState.Players[0].Position.X, 116, 0.001)
}

func TestStepMatchDoesNotMutateInputState(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	matchState.Arrows = make([]ArrowState, 1, 4)
	matchState.Arrows[0] = NewArrow(0, 0, Vector{300, 360}, 0)
	arrowsBefore := slices.Clone(matchState.Arrows)
	steppedMatchState := StepMatch(matchState, newPlayerInputsBySlot(0, fireInput))
	if steppedMatchState.NextArrowID != 1 {
		t.Fatal("test setup: step should have fired")
	}
	if !slices.Equal(matchState.Arrows, arrowsBefore) {
		t.Fatalf("input arrows mutated: %+v", matchState.Arrows)
	}
	if spareArrow := matchState.Arrows[:cap(matchState.Arrows)][1]; spareArrow != (ArrowState{}) {
		t.Fatalf("input backing array written beyond len: %+v", spareArrow)
	}
	if matchState.TickNumber != 0 || matchState.Players[0].FireCooldownRemainingTickCount != 0 {
		t.Fatal("input state mutated")
	}
}

func TestRoundEndClearsArrowsInFlight(t *testing.T) {
	matchState := newRoundMatchState(Vector{100, 360}, Vector{1180, 360})
	matchState.Players[1].HealthPointCount = 20
	otherArrow := NewArrow(1, 0, Vector{300, 360}, 0)
	matchState.Arrows = []ArrowState{arrowHeadingForSecondPlayer(matchState, 0), otherArrow}
	matchState = StepMatch(matchState, [PlayerSlotCount][]PlayerInput{})
	if matchState.Phase != PhaseRoundOver || len(matchState.Arrows) != 0 {
		t.Fatalf("Phase %d arrows %d, want RoundOver and no arrows", matchState.Phase, len(matchState.Arrows))
	}
}
