package client

import (
	"time"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

// InterpolatedArrow is an arrow at the render tick.
type InterpolatedArrow struct {
	ArrowID   uint32
	OwnerSlot uint8
	Position  simulation.Vector
	Velocity  simulation.Vector
}

// InterpolatedView is the world at the render tick.
type InterpolatedView struct {
	PlayerPositions       [simulation.PlayerSlotCount]simulation.Vector
	PlayerAimAngleRadians [simulation.PlayerSlotCount]float32
	// PlayerHealthPointCounts come from the earlier bracketing snapshot, so a health bar drops only when the hit is rendered.
	PlayerHealthPointCounts [simulation.PlayerSlotCount]uint8
	Arrows                  []InterpolatedArrow
}

type bufferedSnapshot struct {
	snapshotMessage protocol.SnapshotMessage
	receivedAt      time.Time
}

// SnapshotBuffer holds recent snapshots and renders a view slightly in the past.
type SnapshotBuffer struct {
	snapshots []bufferedSnapshot
}

// NewSnapshotBuffer returns an empty buffer.
func NewSnapshotBuffer() *SnapshotBuffer {
	return &SnapshotBuffer{}
}

// AddSnapshot stores a snapshot unless its tick is not newer than the newest held.
func (snapshotBuffer *SnapshotBuffer) AddSnapshot(snapshotMessage protocol.SnapshotMessage, receivedAt time.Time) {
	if bufferedSnapshotCount := len(snapshotBuffer.snapshots); bufferedSnapshotCount > 0 && snapshotMessage.TickNumber <= snapshotBuffer.snapshots[bufferedSnapshotCount-1].snapshotMessage.TickNumber {
		return
	}
	snapshotBuffer.snapshots = append(snapshotBuffer.snapshots, bufferedSnapshot{snapshotMessage, receivedAt})
	if overflowCount := len(snapshotBuffer.snapshots) - MaximumBufferedSnapshotCount; overflowCount > 0 {
		snapshotBuffer.snapshots = append(snapshotBuffer.snapshots[:0], snapshotBuffer.snapshots[overflowCount:]...)
	}
}

// LatestSnapshot returns the newest held snapshot.
func (snapshotBuffer *SnapshotBuffer) LatestSnapshot() (protocol.SnapshotMessage, bool) {
	if len(snapshotBuffer.snapshots) == 0 {
		return protocol.SnapshotMessage{}, false
	}
	return snapshotBuffer.snapshots[len(snapshotBuffer.snapshots)-1].snapshotMessage, true
}

// InterpolateView returns the view at the render tick, clamped to the held snapshots.
func (snapshotBuffer *SnapshotBuffer) InterpolateView(now time.Time) (InterpolatedView, bool) {
	bufferedSnapshotCount := len(snapshotBuffer.snapshots)
	if bufferedSnapshotCount == 0 {
		return InterpolatedView{}, false
	}
	newestBufferedSnapshot := snapshotBuffer.snapshots[bufferedSnapshotCount-1]
	newestSnapshotMessage := newestBufferedSnapshot.snapshotMessage
	elapsedSeconds := now.Sub(newestBufferedSnapshot.receivedAt).Seconds()
	renderTickNumber := float64(newestSnapshotMessage.TickNumber) + elapsedSeconds*simulation.TickCountPerSecond - InterpolationDelayTickCount

	oldestSnapshotMessage := snapshotBuffer.snapshots[0].snapshotMessage
	if renderTickNumber <= float64(oldestSnapshotMessage.TickNumber) {
		return viewFromSnapshots(oldestSnapshotMessage, oldestSnapshotMessage, 0), true
	}
	if renderTickNumber >= float64(newestSnapshotMessage.TickNumber) {
		return viewFromSnapshots(newestSnapshotMessage, newestSnapshotMessage, 0), true
	}
	for index := bufferedSnapshotCount - 1; index > 0; index-- {
		earlierSnapshotMessage := snapshotBuffer.snapshots[index-1].snapshotMessage
		laterSnapshotMessage := snapshotBuffer.snapshots[index].snapshotMessage
		if renderTickNumber >= float64(earlierSnapshotMessage.TickNumber) {
			fraction := (renderTickNumber - float64(earlierSnapshotMessage.TickNumber)) / float64(laterSnapshotMessage.TickNumber-earlierSnapshotMessage.TickNumber)
			return viewFromSnapshots(earlierSnapshotMessage, laterSnapshotMessage, float32(fraction)), true
		}
	}
	return viewFromSnapshots(oldestSnapshotMessage, oldestSnapshotMessage, 0), true
}

func viewFromSnapshots(earlierSnapshotMessage protocol.SnapshotMessage, laterSnapshotMessage protocol.SnapshotMessage, fraction float32) InterpolatedView {
	var interpolatedView InterpolatedView
	nearerSnapshotMessage := earlierSnapshotMessage
	if fraction >= 0.5 {
		nearerSnapshotMessage = laterSnapshotMessage
	}
	for slot := range simulation.PlayerSlotCount {
		interpolatedView.PlayerPositions[slot] = lerpVector(earlierSnapshotMessage.Players[slot].Position, laterSnapshotMessage.Players[slot].Position, fraction)
		interpolatedView.PlayerAimAngleRadians[slot] = nearerSnapshotMessage.Players[slot].AimAngleRadians
		interpolatedView.PlayerHealthPointCounts[slot] = earlierSnapshotMessage.Players[slot].HealthPointCount
	}
	for _, laterSnapshotArrow := range laterSnapshotMessage.Arrows {
		for _, earlierSnapshotArrow := range earlierSnapshotMessage.Arrows {
			if earlierSnapshotArrow.ArrowID != laterSnapshotArrow.ArrowID {
				continue
			}
			interpolatedView.Arrows = append(interpolatedView.Arrows, InterpolatedArrow{
				ArrowID:   laterSnapshotArrow.ArrowID,
				OwnerSlot: laterSnapshotArrow.OwnerSlot,
				Position:  lerpVector(earlierSnapshotArrow.Position, laterSnapshotArrow.Position, fraction),
				Velocity:  lerpVector(earlierSnapshotArrow.Velocity, laterSnapshotArrow.Velocity, fraction),
			})
			break
		}
	}
	return interpolatedView
}

func lerpVector(from simulation.Vector, to simulation.Vector, fraction float32) simulation.Vector {
	return from.AddVector(to.SubtractVector(from).ScaleByFactor(fraction))
}
