package client

import (
	"time"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

type InterpolatedArrow struct {
	ArrowID   uint32
	OwnerSlot uint8
	Position  simulation.Vector
	Velocity  simulation.Vector
}

type InterpolatedView struct {
	PlayerPositions       [simulation.PlayerSlotCount]simulation.Vector
	PlayerAimAngleRadians [simulation.PlayerSlotCount]float32
	Arrows                []InterpolatedArrow
}

type bufferedSnapshot struct {
	snapshotMessage protocol.SnapshotMessage
	receivedAt      time.Time
}

// SnapshotBuffer holds recent snapshots and renders a view slightly in the past.
type SnapshotBuffer struct {
	snapshots []bufferedSnapshot
}

func NewSnapshotBuffer() *SnapshotBuffer {
	return &SnapshotBuffer{}
}

// AddSnapshot stores a snapshot unless its tick is not newer than the newest held.
func (snapshotBuffer *SnapshotBuffer) AddSnapshot(snapshotMessage protocol.SnapshotMessage, receivedAt time.Time) {
	if count := len(snapshotBuffer.snapshots); count > 0 && snapshotMessage.TickNumber <= snapshotBuffer.snapshots[count-1].snapshotMessage.TickNumber {
		return
	}
	snapshotBuffer.snapshots = append(snapshotBuffer.snapshots, bufferedSnapshot{snapshotMessage, receivedAt})
	if overflowCount := len(snapshotBuffer.snapshots) - MaximumBufferedSnapshotCount; overflowCount > 0 {
		snapshotBuffer.snapshots = append(snapshotBuffer.snapshots[:0], snapshotBuffer.snapshots[overflowCount:]...)
	}
}

func (snapshotBuffer *SnapshotBuffer) LatestSnapshot() (protocol.SnapshotMessage, bool) {
	if len(snapshotBuffer.snapshots) == 0 {
		return protocol.SnapshotMessage{}, false
	}
	return snapshotBuffer.snapshots[len(snapshotBuffer.snapshots)-1].snapshotMessage, true
}

// InterpolateView returns the view at the render tick, clamped to the held snapshots.
func (snapshotBuffer *SnapshotBuffer) InterpolateView(now time.Time) (InterpolatedView, bool) {
	count := len(snapshotBuffer.snapshots)
	if count == 0 {
		return InterpolatedView{}, false
	}
	newest := snapshotBuffer.snapshots[count-1]
	elapsedSeconds := now.Sub(newest.receivedAt).Seconds()
	renderTick := float64(newest.snapshotMessage.TickNumber) + elapsedSeconds*simulation.TickCountPerSecond - InterpolationDelayTickCount

	oldest := snapshotBuffer.snapshots[0].snapshotMessage
	if renderTick <= float64(oldest.TickNumber) {
		return viewFromSnapshots(oldest, oldest, 0), true
	}
	if renderTick >= float64(newest.snapshotMessage.TickNumber) {
		return viewFromSnapshots(newest.snapshotMessage, newest.snapshotMessage, 0), true
	}
	for index := count - 1; index > 0; index-- {
		earlier := snapshotBuffer.snapshots[index-1].snapshotMessage
		later := snapshotBuffer.snapshots[index].snapshotMessage
		if renderTick >= float64(earlier.TickNumber) {
			fraction := (renderTick - float64(earlier.TickNumber)) / float64(later.TickNumber-earlier.TickNumber)
			return viewFromSnapshots(earlier, later, float32(fraction)), true
		}
	}
	return viewFromSnapshots(oldest, oldest, 0), true
}

func viewFromSnapshots(earlier protocol.SnapshotMessage, later protocol.SnapshotMessage, fraction float32) InterpolatedView {
	var interpolatedView InterpolatedView
	for slot := range simulation.PlayerSlotCount {
		interpolatedView.PlayerPositions[slot] = lerpVector(earlier.Players[slot].Position, later.Players[slot].Position, fraction)
		nearer := earlier
		if fraction >= 0.5 {
			nearer = later
		}
		interpolatedView.PlayerAimAngleRadians[slot] = nearer.Players[slot].AimAngleRadians
	}
	for _, laterArrow := range later.Arrows {
		for _, earlierArrow := range earlier.Arrows {
			if earlierArrow.ArrowID != laterArrow.ArrowID {
				continue
			}
			interpolatedView.Arrows = append(interpolatedView.Arrows, InterpolatedArrow{
				ArrowID:   laterArrow.ArrowID,
				OwnerSlot: laterArrow.OwnerSlot,
				Position:  lerpVector(earlierArrow.Position, laterArrow.Position, fraction),
				Velocity:  lerpVector(earlierArrow.Velocity, laterArrow.Velocity, fraction),
			})
			break
		}
	}
	return interpolatedView
}

func lerpVector(from simulation.Vector, to simulation.Vector, fraction float32) simulation.Vector {
	return from.Add(to.Subtract(from).Scale(fraction))
}
