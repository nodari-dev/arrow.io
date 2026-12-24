package client

import (
	"math"
	"testing"

	"arrowio/internal/simulation"
)

func newRightMovementPlayerInput(sequenceNumber uint32) simulation.PlayerInput {
	return simulation.PlayerInput{SequenceNumber: sequenceNumber, MovementFlags: simulation.MovementFlagRight}
}

// newSnappedPredictor returns a predictor placed at startPosition with nothing pending.
func newSnappedPredictor(startPosition simulation.Vector) *MovementPredictor {
	movementPredictor := NewMovementPredictor()
	movementPredictor.ReconcileWithServerState(startPosition, 0, simulation.PhaseRound)
	return movementPredictor
}

func TestNextPlayerInputIncrementsSequence(t *testing.T) {
	inputSequencer := &InputSequencer{}
	for expectedSequenceNumber := uint32(1); expectedSequenceNumber <= 3; expectedSequenceNumber++ {
		playerInput := inputSequencer.NextPlayerInput(simulation.MovementFlagUp, 1.5, true)
		if playerInput.SequenceNumber != expectedSequenceNumber {
			t.Fatalf("sequence = %d, want %d", playerInput.SequenceNumber, expectedSequenceNumber)
		}
		if playerInput.MovementFlags != simulation.MovementFlagUp || playerInput.AimAngleRadians != 1.5 || !playerInput.IsFireHeld {
			t.Fatalf("input fields not carried: %+v", playerInput)
		}
	}
}

func TestApplyLocalInputMovesImmediately(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 640, Y: 600})
	movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(1), simulation.PhaseRound)
	if got := movementPredictor.PredictedPosition(); got != (simulation.Vector{X: 648, Y: 600}) {
		t.Fatalf("predicted = %+v, want {648 600}", got)
	}
}

func TestApplyLocalInputIgnoresMovementDuringCountdown(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 640, Y: 600})
	movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(1), simulation.PhaseCountdown)
	if got := movementPredictor.PredictedPosition(); got != (simulation.Vector{X: 640, Y: 600}) {
		t.Fatalf("predicted = %+v, want unchanged", got)
	}
	if movementPredictor.PendingInputCount() != 1 {
		t.Fatalf("pending = %d, want 1", movementPredictor.PendingInputCount())
	}
}

func TestReconcileReplaysUnacknowledgedInputs(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 640, Y: 600})
	for sequenceNumber := uint32(1); sequenceNumber <= 5; sequenceNumber++ {
		movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(sequenceNumber), simulation.PhaseRound)
	}
	movementPredictor.ReconcileWithServerState(simulation.Vector{X: 656, Y: 600}, 2, simulation.PhaseRound)
	if got := movementPredictor.PredictedPosition(); got != (simulation.Vector{X: 680, Y: 600}) {
		t.Fatalf("predicted = %+v, want {680 600}", got)
	}
	if movementPredictor.PendingInputCount() != 3 {
		t.Fatalf("pending = %d, want 3", movementPredictor.PendingInputCount())
	}
}

func TestReconcileDoesNotReplayDuringCountdown(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 640, Y: 600})
	movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(1), simulation.PhaseCountdown)
	movementPredictor.ReconcileWithServerState(simulation.Vector{X: 640, Y: 600}, 0, simulation.PhaseCountdown)
	if got := movementPredictor.PredictedPosition(); got != (simulation.Vector{X: 640, Y: 600}) {
		t.Fatalf("predicted = %+v, want {640 600}", got)
	}
}

func TestReconcileSmoothsSmallCorrection(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 640, Y: 600})
	movementPredictor.ReconcileWithServerState(simulation.Vector{X: 636, Y: 600}, 0, simulation.PhaseRound)
	if got := movementPredictor.DisplayedPosition(1); math.Abs(float64(got.X-640)) > 0.001 {
		t.Fatalf("displayed X = %v, want about 640", got.X)
	}
	if got := movementPredictor.LastCorrectionDistanceUnits(); math.Abs(float64(got-4)) > 0.001 {
		t.Fatalf("correction = %v, want 4", got)
	}
	idleInput := simulation.PlayerInput{}
	for range 30 {
		movementPredictor.ApplyLocalInput(idleInput, simulation.PhaseRound)
	}
	if got := movementPredictor.DisplayedPosition(1); math.Abs(float64(got.X-636)) > 0.05 {
		t.Fatalf("displayed X = %v, want about 636", got.X)
	}
}

func TestReconcileSnapsOnLargeCorrection(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 1000, Y: 100})
	spawnPosition := simulation.SpawnPositions[0]
	movementPredictor.ReconcileWithServerState(spawnPosition, 0, simulation.PhaseCountdown)
	for _, tickFraction := range []float32{0, 0.5, 1} {
		if got := movementPredictor.DisplayedPosition(tickFraction); got != spawnPosition {
			t.Fatalf("displayed(%v) = %+v, want spawn %+v", tickFraction, got, spawnPosition)
		}
	}
}

func TestDisplayedPositionLerpsBetweenTicks(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 640, Y: 600})
	movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(1), simulation.PhaseRound)
	if got := movementPredictor.DisplayedPosition(0.5); got != (simulation.Vector{X: 644, Y: 600}) {
		t.Fatalf("displayed = %+v, want {644 600}", got)
	}
}

func TestPendingInputsAreCapped(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 100, Y: 600})
	for sequenceNumber := uint32(1); sequenceNumber <= 200; sequenceNumber++ {
		movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(sequenceNumber), simulation.PhaseRound)
	}
	if movementPredictor.PendingInputCount() != MaximumPendingInputCount {
		t.Fatalf("pending = %d, want %d", movementPredictor.PendingInputCount(), MaximumPendingInputCount)
	}
}

func TestDisplayedPositionIsSpawnWhenCountdownStartsAfterMoving(t *testing.T) {
	movementPredictor := newSnappedPredictor(simulation.Vector{X: 900, Y: 300})
	for sequenceNumber := uint32(1); sequenceNumber <= 10; sequenceNumber++ {
		movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(sequenceNumber), simulation.PhaseRound)
	}
	spawnPosition := simulation.SpawnPositions[0]
	movementPredictor.ReconcileWithServerState(spawnPosition, 4, simulation.PhaseCountdown)
	movementPredictor.ApplyLocalInput(newRightMovementPlayerInput(11), simulation.PhaseCountdown)
	for _, tickFraction := range []float32{0, 0.5, 1} {
		if got := movementPredictor.DisplayedPosition(tickFraction); got != spawnPosition {
			t.Fatalf("displayed(%v) = %+v, want spawn %+v", tickFraction, got, spawnPosition)
		}
	}
}
