package client

import (
	"math"
	"testing"
	"time"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

func newSnapshotMessageAtTick(tickNumber uint32, positionXUnits float32, arrows ...protocol.SnapshotArrow) protocol.SnapshotMessage {
	snapshotMessage := protocol.SnapshotMessage{TickNumber: tickNumber, Phase: simulation.PhaseRound, Arrows: arrows}
	snapshotMessage.Players[1] = protocol.SnapshotPlayer{IsPresent: true, Position: simulation.Vector{X: positionXUnits, Y: 50}, AimAngleRadians: float32(tickNumber)}
	return snapshotMessage
}

func TestInterpolateViewLerpsBetweenSnapshots(t *testing.T) {
	snapshotBuffer := NewSnapshotBuffer()
	receivedAt := time.Unix(1000, 0)
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(10, 0), receivedAt.Add(-33*time.Millisecond))
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(11, 30), receivedAt)
	// render tick = 11 + elapsed*30 - 3 = 10.5 -> elapsed = 2.5/30 s
	now := receivedAt.Add(250 * time.Millisecond / 3)
	interpolatedView, hasView := snapshotBuffer.InterpolateView(now)
	if !hasView {
		t.Fatal("no view")
	}
	if got := interpolatedView.PlayerPositions[1].X; math.Abs(float64(got-15)) > 0.01 {
		t.Fatalf("X = %v, want 15", got)
	}
	if got := interpolatedView.PlayerAimAngleRadians[1]; got != 11 {
		t.Fatalf("aim = %v, want 11 (nearer snapshot)", got)
	}
}

func TestInterpolateViewClampsWithoutExtrapolating(t *testing.T) {
	snapshotBuffer := NewSnapshotBuffer()
	receivedAt := time.Unix(1000, 0)
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(10, 0), receivedAt)
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(11, 30), receivedAt)
	lateInterpolatedView, _ := snapshotBuffer.InterpolateView(receivedAt.Add(10 * time.Second))
	if lateInterpolatedView.PlayerPositions[1].X != 30 {
		t.Fatalf("late X = %v, want 30", lateInterpolatedView.PlayerPositions[1].X)
	}
	earlyInterpolatedView, _ := snapshotBuffer.InterpolateView(receivedAt)
	if earlyInterpolatedView.PlayerPositions[1].X != 0 {
		t.Fatalf("early X = %v, want 0", earlyInterpolatedView.PlayerPositions[1].X)
	}
}

func TestInterpolateViewWithoutSnapshots(t *testing.T) {
	if _, hasView := NewSnapshotBuffer().InterpolateView(time.Unix(1000, 0)); hasView {
		t.Fatal("empty buffer gave a view")
	}
}

func TestAddSnapshotIgnoresOldTicks(t *testing.T) {
	snapshotBuffer := NewSnapshotBuffer()
	receivedAt := time.Unix(1000, 0)
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(10, 0), receivedAt)
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(10, 5), receivedAt)
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(9, 5), receivedAt)
	latestSnapshotMessage, _ := snapshotBuffer.LatestSnapshot()
	if latestSnapshotMessage.TickNumber != 10 || latestSnapshotMessage.Players[1].Position.X != 0 {
		t.Fatalf("latest = %+v", latestSnapshotMessage)
	}
	if len(snapshotBuffer.snapshots) != 1 {
		t.Fatalf("held %d snapshots, want 1", len(snapshotBuffer.snapshots))
	}
}

func TestAddSnapshotKeepsThirty(t *testing.T) {
	snapshotBuffer := NewSnapshotBuffer()
	for tickNumber := uint32(1); tickNumber <= 50; tickNumber++ {
		snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(tickNumber, 0), time.Unix(1000, 0))
	}
	if len(snapshotBuffer.snapshots) != MaximumBufferedSnapshotCount {
		t.Fatalf("held %d", len(snapshotBuffer.snapshots))
	}
}

func TestInterpolateViewDropsArrowMissingFromOneSnapshot(t *testing.T) {
	snapshotBuffer := NewSnapshotBuffer()
	receivedAt := time.Unix(1000, 0)
	bothSnapshotArrow := protocol.SnapshotArrow{ArrowID: 1, OwnerSlot: 0, Position: simulation.Vector{X: 0, Y: 10}}
	bothLaterSnapshotArrow := bothSnapshotArrow
	bothLaterSnapshotArrow.Position.X = 24
	onlyEarlySnapshotArrow := protocol.SnapshotArrow{ArrowID: 2}
	onlyLateSnapshotArrow := protocol.SnapshotArrow{ArrowID: 3}
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(10, 0, bothSnapshotArrow, onlyEarlySnapshotArrow), receivedAt)
	snapshotBuffer.AddSnapshot(newSnapshotMessageAtTick(11, 0, bothLaterSnapshotArrow, onlyLateSnapshotArrow), receivedAt)
	now := receivedAt.Add(250 * time.Millisecond / 3)
	interpolatedView, _ := snapshotBuffer.InterpolateView(now)
	if len(interpolatedView.Arrows) != 1 || interpolatedView.Arrows[0].ArrowID != 1 {
		t.Fatalf("arrows = %+v", interpolatedView.Arrows)
	}
	if got := interpolatedView.Arrows[0].Position.X; math.Abs(float64(got-12)) > 0.01 {
		t.Fatalf("arrow X = %v, want 12", got)
	}
}

func TestInterpolateViewUsesEarlierSnapshotHealth(t *testing.T) {
	snapshotBuffer := NewSnapshotBuffer()
	receivedAt := time.Unix(1000, 0)
	earlierSnapshotMessage := newSnapshotMessageAtTick(10, 0)
	earlierSnapshotMessage.Players[1].HealthPointCount = 100
	laterSnapshotMessage := newSnapshotMessageAtTick(11, 30)
	laterSnapshotMessage.Players[1].HealthPointCount = 80
	snapshotBuffer.AddSnapshot(earlierSnapshotMessage, receivedAt.Add(-33*time.Millisecond))
	snapshotBuffer.AddSnapshot(laterSnapshotMessage, receivedAt)
	interpolatedView, hasView := snapshotBuffer.InterpolateView(receivedAt.Add(250 * time.Millisecond / 3))
	if !hasView {
		t.Fatal("no view")
	}
	if got := interpolatedView.PlayerHealthPointCounts[1]; got != 100 {
		t.Fatalf("health = %d, want 100 (earlier snapshot)", got)
	}
}
