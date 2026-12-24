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

func newRightMovementPlayerInput(sequenceNumber uint32) simulation.PlayerInput {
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
	firstPlayerSlot, _, _ := matchRunner.JoinPlayer()
	_, secondOutgoingMessages, _ := matchRunner.JoinPlayer()
	for tickIndex := 0; tickIndex < simulation.TickCountFromMilliseconds(simulation.CountdownDurationMilliseconds); tickIndex++ {
		matchRunner.StepTick()
	}
	matchRunner.QueuePlayerInput(1, simulation.PlayerInput{SequenceNumber: 1, MovementFlags: simulation.MovementFlagUp, IsFireHeld: true})
	inRoundSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, secondOutgoingMessages)
	if inRoundSnapshotMessage.Phase != simulation.PhaseRound || len(inRoundSnapshotMessage.Arrows) == 0 {
		t.Fatalf("setup: phase %d arrows %d, want round with an arrow in flight", inRoundSnapshotMessage.Phase, len(inRoundSnapshotMessage.Arrows))
	}

	matchRunner.LeavePlayer(firstPlayerSlot)
	rejoinedPlayerSlot, _, isJoined := matchRunner.JoinPlayer()
	if !isJoined || rejoinedPlayerSlot != 0 {
		t.Fatalf("rejoin: slot %d joined %v", rejoinedPlayerSlot, isJoined)
	}
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, secondOutgoingMessages)
	if snapshotMessage.Phase != simulation.PhaseCountdown {
		t.Fatalf("phase %d, want countdown", snapshotMessage.Phase)
	}
	if snapshotMessage.PhaseRemainingMilliseconds < simulation.CountdownDurationMilliseconds-100 {
		t.Fatalf("countdown remaining %d ms, want near %d", snapshotMessage.PhaseRemainingMilliseconds, simulation.CountdownDurationMilliseconds)
	}
	if len(snapshotMessage.Arrows) != 0 {
		t.Fatalf("%d arrows survived the rejoin", len(snapshotMessage.Arrows))
	}
	for slot, snapshotPlayer := range snapshotMessage.Players {
		if snapshotPlayer.RoundWinCount != 0 {
			t.Fatalf("slot %d round wins %d, want 0", slot, snapshotPlayer.RoundWinCount)
		}
		if snapshotPlayer.Position != simulation.SpawnPositions[slot] {
			t.Fatalf("slot %d at %v, want spawn %v", slot, snapshotPlayer.Position, simulation.SpawnPositions[slot])
		}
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
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(1))
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if lastAppliedInputSequenceNumber := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != 1 {
		t.Fatalf("ack %d, want 1", lastAppliedInputSequenceNumber)
	}
}

func TestStepTickReusesLastInputWithoutAcknowledging(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(1))
	firstSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	secondSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if secondSnapshotMessage.Players[0].Position.X <= firstSnapshotMessage.Players[0].Position.X {
		t.Fatalf("not moved again: %v -> %v", firstSnapshotMessage.Players[0].Position, secondSnapshotMessage.Players[0].Position)
	}
	if lastAppliedInputSequenceNumber := secondSnapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != 1 {
		t.Fatalf("ack %d, want 1", lastAppliedInputSequenceNumber)
	}
}

func TestStepTickIdlesPlayerAfterInputReuseLimit(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(1))
	previousSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	for reuseTickCount := 1; reuseTickCount <= MaximumInputReuseTickCount; reuseTickCount++ {
		currentSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
		if currentSnapshotMessage.Players[0].Position.X <= previousSnapshotMessage.Players[0].Position.X {
			t.Fatalf("reuse tick %d did not move", reuseTickCount)
		}
		previousSnapshotMessage = currentSnapshotMessage
	}
	idleSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if idleSnapshotMessage.Players[0].Position != previousSnapshotMessage.Players[0].Position {
		t.Fatalf("idle tick moved: %v -> %v", previousSnapshotMessage.Players[0].Position, idleSnapshotMessage.Players[0].Position)
	}
	if idleSnapshotMessage.Players[0].AimAngleRadians != 0.5 {
		t.Fatalf("aim %v, want 0.5", idleSnapshotMessage.Players[0].AimAngleRadians)
	}
	if idleSnapshotMessage.Players[0].LastAppliedInputSequenceNumber != 1 {
		t.Fatalf("ack %d, want 1", idleSnapshotMessage.Players[0].LastAppliedInputSequenceNumber)
	}
}

func TestStepTickResetsReuseCountWhenRealInputArrives(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(1))
	stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	for tickIndex := 0; tickIndex < MaximumInputReuseTickCount+3; tickIndex++ {
		stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	}
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(2))
	previousSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	currentSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if currentSnapshotMessage.Players[0].Position.X <= previousSnapshotMessage.Players[0].Position.X {
		t.Fatal("reuse after fresh input did not move")
	}
}

func TestStepTickUsesIdleInputBeforeAnyInputArrives(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	firstSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	secondSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if firstSnapshotMessage.Players[0].Position != secondSnapshotMessage.Players[0].Position {
		t.Fatal("player moved without input")
	}
}

func TestStepTickCatchesUpWhenQueueBacksUp(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(1))
	stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	reusedSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages) // queue empty: reuse, one tick owed
	for sequenceNumber := uint32(2); sequenceNumber <= 4; sequenceNumber++ {
		matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(sequenceNumber))
	}
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if lastAppliedInputSequenceNumber := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != 3 {
		t.Fatalf("ack %d, want 3", lastAppliedInputSequenceNumber)
	}
	expectedPosition := simulation.MovePlayer(simulation.MovePlayer(reusedSnapshotMessage.Players[0].Position, simulation.MovementFlagRight), simulation.MovementFlagRight)
	if snapshotMessage.Players[0].Position != expectedPosition {
		t.Fatalf("position %v, want two movement steps %v", snapshotMessage.Players[0].Position, expectedPosition)
	}
}

func newDownMovementPlayerInput(sequenceNumber uint32) simulation.PlayerInput {
	return simulation.PlayerInput{SequenceNumber: sequenceNumber, MovementFlags: simulation.MovementFlagDown}
}

func TestStepTickAppliesOneInputPerTickWhenClientSendsTwicePerTick(t *testing.T) {
	const tickCount = 30
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	var snapshotMessage protocol.SnapshotMessage
	sequenceNumber := uint32(0)
	for range tickCount {
		for range 2 {
			sequenceNumber++
			matchRunner.QueuePlayerInput(0, newDownMovementPlayerInput(sequenceNumber))
		}
		snapshotMessage = stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	}
	expectedPosition := simulation.SpawnPositions[0]
	for range tickCount {
		expectedPosition = simulation.MovePlayer(expectedPosition, simulation.MovementFlagDown)
	}
	doubledPosition := expectedPosition
	for range tickCount {
		doubledPosition = simulation.MovePlayer(doubledPosition, simulation.MovementFlagDown)
	}
	if expectedPosition == doubledPosition {
		t.Fatal("setup: one and two inputs per tick reach the same position")
	}
	if snapshotMessage.Players[0].Position != expectedPosition {
		t.Fatalf("position %v, want %v (one input per tick; doubled would be %v)", snapshotMessage.Players[0].Position, expectedPosition, doubledPosition)
	}
}

func TestStepTickCatchUpRepaysOnlyReusedTicks(t *testing.T) {
	const tickCount = 8
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(1))
	stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	stepTickAndReadSnapshot(t, matchRunner, outgoingMessages) // one reused tick owed
	sequenceNumber := uint32(1)
	for range 3 {
		sequenceNumber++
		matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(sequenceNumber))
	}
	var snapshotMessage protocol.SnapshotMessage
	for range tickCount {
		sequenceNumber++
		matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(sequenceNumber))
		snapshotMessage = stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	}
	// One input per tick plus exactly one extra for the single reused tick.
	if lastAppliedInputSequenceNumber := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != 1+tickCount+1 {
		t.Fatalf("ack %d, want %d", lastAppliedInputSequenceNumber, 1+tickCount+1)
	}
}

func TestStepTickCapsOwedCatchUpTicks(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	for range 3 * MaximumOwedCatchUpTickCount {
		stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	}
	sequenceNumber := uint32(0)
	var snapshotMessage protocol.SnapshotMessage
	const tickCount = 20
	for range tickCount {
		for range 2 {
			sequenceNumber++
			matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(sequenceNumber))
		}
		snapshotMessage = stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	}
	expectedPosition := simulation.SpawnPositions[0]
	for range tickCount + MaximumOwedCatchUpTickCount {
		expectedPosition = simulation.MovePlayer(expectedPosition, simulation.MovementFlagRight)
	}
	if snapshotMessage.Players[0].Position != expectedPosition {
		t.Fatalf("position %v, want %v (%d ticks plus at most %d repaid)", snapshotMessage.Players[0].Position, expectedPosition, tickCount, MaximumOwedCatchUpTickCount)
	}
}

func TestQueuePlayerInputDropsOldestBeyondFour(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	for sequenceNumber := uint32(1); sequenceNumber <= 5; sequenceNumber++ {
		matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(sequenceNumber))
	}
	// Queue holds 2..5 and no tick is owed: each tick applies one input.
	for tickIndex, expectedLastAppliedInputSequenceNumber := range []uint32{2, 3, 4, 5} {
		snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
		if lastAppliedInputSequenceNumber := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != expectedLastAppliedInputSequenceNumber {
			t.Fatalf("tick %d ack %d, want %d", tickIndex+1, lastAppliedInputSequenceNumber, expectedLastAppliedInputSequenceNumber)
		}
	}
}

func TestQueuePlayerInputIgnoresStaleSequenceNumbers(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(5))
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(5))
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(3))
	firstSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if lastAppliedInputSequenceNumber := firstSnapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != 5 {
		t.Fatalf("ack %d, want 5", lastAppliedInputSequenceNumber)
	}
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(4)) // stale even though queue is empty
	secondSnapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if lastAppliedInputSequenceNumber := secondSnapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != 5 {
		t.Fatalf("stale input acknowledged: %d", lastAppliedInputSequenceNumber)
	}
}

func TestQueuePlayerInputIgnoresUnjoinedSlot(t *testing.T) {
	matchRunner, outgoingMessages := joinSinglePlayer(t)
	matchRunner.QueuePlayerInput(1, newRightMovementPlayerInput(1))
	matchRunner.QueuePlayerInput(7, newRightMovementPlayerInput(1))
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
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(9))
	matchRunner.LeavePlayer(0)
	_, outgoingMessages, _ := matchRunner.JoinPlayer()
	matchRunner.QueuePlayerInput(0, newRightMovementPlayerInput(1)) // lower than the old sequence number, must be accepted
	for tickIndex := 0; tickIndex < simulation.TickCountFromMilliseconds(simulation.CountdownDurationMilliseconds); tickIndex++ {
		matchRunner.StepTick()
	}
	snapshotMessage := stepTickAndReadSnapshot(t, matchRunner, outgoingMessages)
	if snapshotMessage.Phase != simulation.PhaseRound {
		t.Fatalf("phase %d, want round", snapshotMessage.Phase)
	}
	if lastAppliedInputSequenceNumber := snapshotMessage.Players[0].LastAppliedInputSequenceNumber; lastAppliedInputSequenceNumber != 1 {
		t.Fatalf("ack %d, want 1", lastAppliedInputSequenceNumber)
	}
}

func TestStepTickDoesNotBlockOnSlowReader(t *testing.T) {
	matchRunner, _ := joinSinglePlayer(t)
	stepsDoneChannel := make(chan struct{})
	go func() {
		for tickIndex := 0; tickIndex < 100; tickIndex++ {
			matchRunner.StepTick()
		}
		close(stepsDoneChannel)
	}()
	select {
	case <-stepsDoneChannel:
	case <-time.After(2 * time.Second):
		t.Fatal("StepTick blocked on a slow reader")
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
	runContext, cancelRunContext := context.WithCancel(context.Background())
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
	cancelRunContext()
	select {
	case <-doneChannel:
	case <-time.After(2 * time.Second):
		t.Fatal("RunTicks did not stop")
	}
}
