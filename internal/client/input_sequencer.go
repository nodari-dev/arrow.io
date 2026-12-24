// Package client holds the host-testable netcode of the browser client:
// input sequencing, prediction, reconciliation, interpolation and the connection.
package client

import "arrowio/internal/simulation"

const (
	// SnapCorrectionDistanceUnits is the correction length above which the view snaps instead of smoothing.
	SnapCorrectionDistanceUnits = 64
	// CorrectionDecayFactorPerTick is the share of the correction offset kept after each local input tick.
	CorrectionDecayFactorPerTick = 0.8
	// MaximumPendingInputCount is how many unacknowledged inputs are kept for replay.
	MaximumPendingInputCount = 90
	// InterpolationDelayTickCount is how many ticks the rendered view trails the newest snapshot.
	InterpolationDelayTickCount = 3
	// MaximumBufferedSnapshotCount is how many snapshots the buffer holds.
	MaximumBufferedSnapshotCount = 30
	// RenderClockCorrectionFactorPerFrame is the share of the gap to the target render tick closed on each rendered frame.
	RenderClockCorrectionFactorPerFrame = 0.1
	// MaximumRenderClockDriftTickCount is the gap to the target render tick above which the render clock snaps.
	MaximumRenderClockDriftTickCount = 2
)

// InputSequencer numbers local inputs, starting at 1.
type InputSequencer struct {
	lastSequenceNumber uint32
}

// NextPlayerInput builds the next numbered input.
func (inputSequencer *InputSequencer) NextPlayerInput(movementFlags simulation.MovementFlags, aimAngleRadians float32, isFireHeld bool) simulation.PlayerInput {
	inputSequencer.lastSequenceNumber++
	return simulation.PlayerInput{
		SequenceNumber:  inputSequencer.lastSequenceNumber,
		MovementFlags:   movementFlags,
		AimAngleRadians: aimAngleRadians,
		IsFireHeld:      isFireHeld,
	}
}
