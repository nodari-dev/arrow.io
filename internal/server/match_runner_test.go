package server

import (
	"context"
	"testing"
	"time"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

func decodeSnapshotMessage(t *testing.T, messageBytes []byte) protocol.SnapshotMessage {
	t.Helper()
	serverMessage, err := protocol.DecodeServerMessage(messageBytes)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	snapshotMessage, isSnapshot := serverMessage.(protocol.SnapshotMessage)
	if !isSnapshot {
		t.Fatalf("expected snapshot, got %T", serverMessage)
	}
	return snapshotMessage
}

// stepTickAndReadSnapshot drains stale messages, steps one tick and returns the new snapshot.
func stepTickAndReadSnapshot(t *testing.T, matchRunner *MatchRunner, outgoingMessages <-chan []byte) protocol.SnapshotMessage {
	t.Helper()
	for len(outgoingMessages) > 0 {
		<-outgoingMessages
	}
	matchRunner.StepTick()
	select {
	case messageBytes := <-outgoingMessages:
		return decodeSnapshotMessage(t, messageBytes)
	default:
		t.Fatal("no snapshot sent")
		return protocol.SnapshotMessage{}
	}
}

func joinSinglePlayer(t *testing.T) (*MatchRunner, <-chan []byte) {
	t.Helper()
	matchRunner := NewMatchRunner()
	playerSlot, outgoingMessages, isJoined := matchRunner.JoinPlayer()
	if !isJoined || playerSlot != 0 {
		t.Fatalf("join: slot %d joined %v", playerSlot, isJoined)
	}
	return matchRunner, outgoingMessages
}

func rightInput(sequenceNumber uint32) simulation.PlayerInput {
	return simulation.PlayerInput{SequenceNumber: sequenceNumber, MovementFlags: simulation.MovementFlagRight, AimAngleRadians: 0.5}
}

func TestJoinPlayerFillsTwoSlotsThenRejects(t *testing.T) {
	matchRunner := NewMatchRunner()
	for expectedSlot := uint8(0); expectedSlot < simulation.PlayerSlotCount; expectedSlot++ {
		playerSlot, _, isJoined := matchRunner.JoinPlayer()
		if !isJoined || playerSlot != expectedSlot {
			t.Fatalf("join %d: slot %d joined %v", expectedSlot, playerSlot, isJoined)
		}
	}
	if _, _, isJoined := matchRunner.JoinPlayer(); isJoined {
		t.Fatal("third join accepted")
	}
}

func TestJoinAfterLeaveReusesFreeSlot(t *testing.T) {
	matchRunner := NewMatchRunner()
	_, _, _ = matchRunner.JoinPlayer()
	_, secondOutgoingMessages, _ := matchRunner.JoinPlayer()
	matchRunner.LeavePlayer(0)
	playerSlot, _, isJoined := matchRunner.JoinPlayer()
	if !isJoined || playerSlot != 0 {
		t.Fatalf("rejoin: slot %d joined %v", playerSlot, isJoined)
	}
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, secondOutgoingMessages)
	if snapshotMessage.Phase != simulation.PhaseCountdown {
		t.Fatalf("phase %d, want countdown", snapshotMessage.Phase)
	}
}

func TestStepTickSendsSnapshotToEachPlayer(t *testing.T) {
	matchRunner := NewMatchRunner()
	_, firstOutgoingMessages, _ := matchRunner.JoinPlayer()
	_, secondOutgoingMessages, _ := matchRunner.JoinPlayer()
	matchRunner.StepTick()
	for slot, outgoingMessages := range [](<-chan []byte){firstOutgoingMessages, secondOutgoingMessages} {
		snapshotMessage := decodeSnapshotMessage(t, <-outgoingMessages)
		if !snapshotMessage.Players[0].IsPresent || !snapshotMessage.Players[1].IsPresent {
			t.Fatalf("slot %d: players not present in snapshot", slot)
		}
	}
}

func TestStepTickSkipsEmptySlot(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if snapshotMessage.Players[1].IsPresent {
		t.Fatal("slot 1 present")
	}
}

func TestStepTickAcknowledgesAppliedInput(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, rightInput(1))
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if got := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; got != 1 {
		t.Fatalf("ack %d, want 1", got)
	}
}

func TestStepTickReusesLastInputWithoutAcknowledging(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, rightInput(1))
	first := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	second := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if second.Players[0].Position.X <= first.Players[0].Position.X {
		t.Fatalf("not moved again: %v -> %v", first.Players[0].Position, second.Players[0].Position)
	}
	if got := second.Players[0].LastAppliedInputSequenceNumber; got != 1 {
		t.Fatalf("ack %d, want 1", got)
	}
}

func TestStepTickIdlesPlayerAfterInputReuseLimit(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, rightInput(1))
	previous := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	for reuseTickCount := 1; reuseTickCount <= MaximumInputReuseTickCount; reuseTickCount++ {
		current := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
		if current.Players[0].Position.X <= previous.Players[0].Position.X {
			t.Fatalf("reuse tick %d did not move", reuseTickCount)
		}
		previous = current
	}
	idle := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if idle.Players[0].Position != previous.Players[0].Position {
		t.Fatalf("idle tick moved: %v -> %v", previous.Players[0].Position, idle.Players[0].Position)
	}
	if idle.Players[0].AimAngleRadians != 0.5 {
		t.Fatalf("aim %v, want 0.5", idle.Players[0].AimAngleRadians)
	}
	if idle.Players[0].LastAppliedInputSequenceNumber != 1 {
		t.Fatalf("ack %d, want 1", idle.Players[0].LastAppliedInputSequenceNumber)
	}
}

func TestStepTickResetsReuseCountWhenRealInputArrives(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, rightInput(1))
	stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	for tickIndex := 0; tickIndex < MaximumInputReuseTickCount+3; tickIndex++ {
		stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	}
	matchRunner.QueuePlayerInput(0, rightInput(2))
	previous := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	current := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if current.Players[0].Position.X <= previous.Players[0].Position.X {
		t.Fatal("reuse after fresh input did not move")
	}
}

func TestStepTickUsesIdleInputBeforeAnyInputArrives(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	first := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	second := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if first.Players[0].Position != second.Players[0].Position {
		t.Fatal("player moved without input")
	}
}

func TestStepTickCatchesUpWhenQueueBacksUp(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	for sequenceNumber := uint32(1); sequenceNumber <= 3; sequenceNumber++ {
		matchRunner.QueuePlayerInput(0, rightInput(sequenceNumber))
	}
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if got := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; got != 2 {
		t.Fatalf("ack %d, want 2", got)
	}
}

func TestQueuePlayerInputDropsOldestBeyondFour(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	for sequenceNumber := uint32(1); sequenceNumber <= 5; sequenceNumber++ {
		matchRunner.QueuePlayerInput(0, rightInput(sequenceNumber))
	}
	// Queue holds 2..5: tick 1 applies 2,3 (backed up), tick 2 applies 4, tick 3 applies 5.
	for tickIndex, expectedAck := range []uint32{3, 4, 5} {
		snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
		if got := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; got != expectedAck {
			t.Fatalf("tick %d ack %d, want %d", tickIndex+1, got, expectedAck)
		}
	}
}

func TestQueuePlayerInputIgnoresStaleSequenceNumbers(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, rightInput(5))
	matchRunner.QueuePlayerInput(0, rightInput(5))
	matchRunner.QueuePlayerInput(0, rightInput(3))
	first := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if got := first.Players[0].LastAppliedInputSequenceNumber; got != 5 {
		t.Fatalf("ack %d, want 5", got)
	}
	matchRunner.QueuePlayerInput(0, rightInput(4)) // stale even though queue is empty
	second := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if got := second.Players[0].LastAppliedInputSequenceNumber; got != 5 {
		t.Fatalf("stale input acknowledged: %d", got)
	}
}

func TestQueuePlayerInputIgnoresUnjoinedSlot(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(1, rightInput(1))
	matchRunner.QueuePlayerInput(7, rightInput(1))
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if snapshotMessage.Players[1].LastAppliedInputSequenceNumber != 0 {
		t.Fatal("input for unjoined slot acknowledged")
	}
	_, _, _ = matchRunner.JoinPlayer()
	snapshotMessage = stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if snapshotMessage.Players[1].LastAppliedInputSequenceNumber != 0 {
		t.Fatal("stale queued input leaked to new player")
	}
}

func TestJoinPlayerResetsSlotInputState(t *testing.T) {
	matchRunner := NewMatchRunner()
	_, _, _ = matchRunner.JoinPlayer()
	_, _, _ = matchRunner.JoinPlayer()
	matchRunner.QueuePlayerInput(0, rightInput(9))
	matchRunner.LeavePlayer(0)
	_, outgoingMessages, _ := matchRunner.JoinPlayer()
	matchRunner.QueuePlayerInput(0, rightInput(1)) // lower than the old sequence number, must be accepted
	for tickIndex := 0; tickIndex < simulation.TickCountFromMilliseconds(simulation.CountdownDurationMilliseconds); tickIndex++ {
		matchRunner.StepTick()
	}
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if snapshotMessage.Phase != simulation.PhaseRound {
		t.Fatalf("phase %d, want round", snapshotMessage.Phase)
	}
	if got := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; got != 1 {
		t.Fatalf("ack %d, want 1", got)
	}
}

func TestStepTickDoesNotBlockOnSlowReader(t *testing.T) {
	matchRunner, _ := joinSinglePlayer(t)
	for tickIndex := 0; tickIndex < 100; tickIndex++ {
		matchRunner.StepTick()
	}
}

func TestLeavePlayerClosesOutgoingChannel(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.LeavePlayer(0)
	if _, isOpen := <-outgoingMessages; isOpen {
		t.Fatal("channel still open")
	}
	matchRunner.LeavePlayer(0) // no-op, must not panic
	matchRunner.StepTick()
}

func TestRunTicksStepsUntilContextDone(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	runContext, cancel := context.WithCancel(context.Background())
	doneChannel := make(chan struct{})
	go func() {
		matchRunner.RunTicks(runContext)
		close(doneChannel)
	}()
	select {
	case <-outgoingMessages:
	case <-time.After(2 * time.Second):
		t.Fatal("no snapshot from RunTicks")
	}
	cancel()
	select {
	case <-doneChannel:
	case <-time.After(2 * time.Second):
		t.Fatal("RunTicks did not stop")
	}
}
