package client

import (
	"arrowio/internal/simulation"
)

// MovementPredictor predicts the local player's movement and reconciles it with server state.
type MovementPredictor struct {
	predictedPosition           simulation.Vector
	lastMovementFlags           simulation.MovementFlags
	isMovementAllowed           bool
	correctionOffset            simulation.Vector
	lastCorrectionDistanceUnits float32
	pendingInputs               []simulation.PlayerInput
}

// NewMovementPredictor returns a predictor starting at the origin.
func NewMovementPredictor() *MovementPredictor {
	return &MovementPredictor{}
}

// ApplyLocalInput records the input as pending and moves the prediction one tick when movement is allowed.
func (movementPredictor *MovementPredictor) ApplyLocalInput(playerInput simulation.PlayerInput, phase simulation.Phase) {
	movementPredictor.lastMovementFlags = playerInput.MovementFlags
	movementPredictor.isMovementAllowed = simulation.IsMovementAllowed(phase)
	if movementPredictor.isMovementAllowed {
		movementPredictor.predictedPosition = simulation.MovePlayer(movementPredictor.predictedPosition, playerInput.MovementFlags)
	}
	movementPredictor.correctionOffset = movementPredictor.correctionOffset.ScaleByFactor(CorrectionDecayFactorPerTick)
	movementPredictor.pendingInputs = append(movementPredictor.pendingInputs, playerInput)
	if overflowCount := len(movementPredictor.pendingInputs) - MaximumPendingInputCount; overflowCount > 0 {
		movementPredictor.pendingInputs = append(movementPredictor.pendingInputs[:0], movementPredictor.pendingInputs[overflowCount:]...)
	}
}

// ReconcileWithServerState restarts the prediction from the authoritative position and replays unacknowledged inputs.
func (movementPredictor *MovementPredictor) ReconcileWithServerState(serverPosition simulation.Vector, lastAppliedInputSequenceNumber uint32, phase simulation.Phase) {
	keptInputCount := 0
	for _, pendingInput := range movementPredictor.pendingInputs {
		if pendingInput.SequenceNumber > lastAppliedInputSequenceNumber {
			movementPredictor.pendingInputs[keptInputCount] = pendingInput
			keptInputCount++
		}
	}
	movementPredictor.pendingInputs = movementPredictor.pendingInputs[:keptInputCount]

	movementPredictor.isMovementAllowed = simulation.IsMovementAllowed(phase)
	newPredictedPosition := serverPosition
	if movementPredictor.isMovementAllowed {
		for _, pendingInput := range movementPredictor.pendingInputs {
			newPredictedPosition = simulation.MovePlayer(newPredictedPosition, pendingInput.MovementFlags)
		}
	}

	positionShift := movementPredictor.predictedPosition.SubtractVector(newPredictedPosition)
	movementPredictor.lastCorrectionDistanceUnits = positionShift.LengthUnits()
	movementPredictor.correctionOffset = movementPredictor.correctionOffset.AddVector(positionShift)
	if movementPredictor.correctionOffset.LengthUnits() > SnapCorrectionDistanceUnits {
		movementPredictor.correctionOffset = simulation.Vector{}
	}
	movementPredictor.predictedPosition = newPredictedPosition
}

// PredictedPosition is the predicted position at the latest input tick.
func (movementPredictor *MovementPredictor) PredictedPosition() simulation.Vector {
	return movementPredictor.predictedPosition
}

// DisplayedPosition renders one tick ahead so a key press shows on the very next frame:
// at tickFraction 0 it is the predicted position (the latest input already applied), and it
// moves toward where the latest movement flags take the player on the next tick, through
// MovePlayer so walls and bounds still hold. While a key is held the next input lands exactly
// there, so motion stays continuous; on release or a turn the frame after the next input pulls
// back by at most the part of one tick already shown. The correction offset is added on top.
func (movementPredictor *MovementPredictor) DisplayedPosition(tickFraction float32) simulation.Vector {
	tickFraction = min(max(tickFraction, 0), 1)
	nextTickPosition := movementPredictor.predictedPosition
	if movementPredictor.isMovementAllowed {
		nextTickPosition = simulation.MovePlayer(movementPredictor.predictedPosition, movementPredictor.lastMovementFlags)
	}
	return lerpVector(movementPredictor.predictedPosition, nextTickPosition, tickFraction).AddVector(movementPredictor.correctionOffset)
}

// LastCorrectionDistanceUnits is the length of the correction made by the latest reconcile.
func (movementPredictor *MovementPredictor) LastCorrectionDistanceUnits() float32 {
	return movementPredictor.lastCorrectionDistanceUnits
}

// PendingInputCount is how many unacknowledged inputs are held for replay.
func (movementPredictor *MovementPredictor) PendingInputCount() int {
	return len(movementPredictor.pendingInputs)
}
