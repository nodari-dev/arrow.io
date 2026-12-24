package client

import (
	"arrowio/internal/simulation"
)

// MovementPredictor predicts the local player's movement and reconciles it with server state.
type MovementPredictor struct {
	previousPredictedPosition   simulation.Vector
	predictedPosition           simulation.Vector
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
	movementPredictor.previousPredictedPosition = movementPredictor.predictedPosition
	if simulation.IsMovementAllowed(phase) {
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

	newPredictedPosition := serverPosition
	if simulation.IsMovementAllowed(phase) {
		for _, pendingInput := range movementPredictor.pendingInputs {
			newPredictedPosition = simulation.MovePlayer(newPredictedPosition, pendingInput.MovementFlags)
		}
	}

	positionShift := movementPredictor.predictedPosition.SubtractVector(newPredictedPosition)
	movementPredictor.lastCorrectionDistanceUnits = positionShift.LengthUnits()
	movementPredictor.correctionOffset = movementPredictor.correctionOffset.AddVector(positionShift)
	if movementPredictor.correctionOffset.LengthUnits() > SnapCorrectionDistanceUnits {
		movementPredictor.correctionOffset = simulation.Vector{}
		movementPredictor.previousPredictedPosition = newPredictedPosition
	} else {
		movementPredictor.previousPredictedPosition = movementPredictor.previousPredictedPosition.SubtractVector(positionShift)
	}
	movementPredictor.predictedPosition = newPredictedPosition
}

// PredictedPosition is the predicted position at the latest input tick.
func (movementPredictor *MovementPredictor) PredictedPosition() simulation.Vector {
	return movementPredictor.predictedPosition
}

// DisplayedPosition interpolates between the last two predicted tick positions and adds the correction offset.
func (movementPredictor *MovementPredictor) DisplayedPosition(tickFraction float32) simulation.Vector {
	tickFraction = min(max(tickFraction, 0), 1)
	tickMovement := movementPredictor.predictedPosition.SubtractVector(movementPredictor.previousPredictedPosition)
	return movementPredictor.previousPredictedPosition.AddVector(tickMovement.ScaleByFactor(tickFraction)).AddVector(movementPredictor.correctionOffset)
}

// LastCorrectionDistanceUnits is the length of the correction made by the latest reconcile.
func (movementPredictor *MovementPredictor) LastCorrectionDistanceUnits() float32 {
	return movementPredictor.lastCorrectionDistanceUnits
}

// PendingInputCount is how many unacknowledged inputs are held for replay.
func (movementPredictor *MovementPredictor) PendingInputCount() int {
	return len(movementPredictor.pendingInputs)
}
