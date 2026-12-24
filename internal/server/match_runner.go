// Package server runs the authoritative match and talks to clients.
package server

import (
	"context"
	"sync"
	"time"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

const (
	MaximumQueuedInputCount          = 4
	CatchUpQueuedInputCountThreshold = 2
	MaximumInputReuseTickCount       = 15
	OutgoingMessageBufferCount       = 8
)

// playerInputState is the per-slot input bookkeeping.
type playerInputState struct {
	queuedPlayerInputs             []simulation.PlayerInput
	lastQueuedSequenceNumber       uint32
	lastAppliedPlayerInput         simulation.PlayerInput
	lastAppliedInputSequenceNumber uint32
	consecutiveInputReuseTickCount int
}

// MatchRunner owns the match state and advances it one tick at a time.
type MatchRunner struct {
	mutex                         sync.Mutex
	matchState                    simulation.MatchState
	isJoinedBySlot                [simulation.PlayerSlotCount]bool
	playerInputStates             [simulation.PlayerSlotCount]playerInputState
	outgoingMessageChannelsBySlot [simulation.PlayerSlotCount]chan []byte
}

func NewMatchRunner() *MatchRunner {
	return &MatchRunner{matchState: simulation.NewMatchState()}
}

// JoinPlayer seats a player in the lowest free slot.
func (matchRunner *MatchRunner) JoinPlayer() (playerSlot uint8, outgoingMessages <-chan []byte, isJoined bool) {
	matchRunner.mutex.Lock()
	defer matchRunner.mutex.Unlock()
	for slot := range matchRunner.isJoinedBySlot {
		if matchRunner.isJoinedBySlot[slot] {
			continue
		}
		matchRunner.isJoinedBySlot[slot] = true
		matchRunner.playerInputStates[slot] = playerInputState{}
		matchRunner.outgoingMessageChannelsBySlot[slot] = make(chan []byte, OutgoingMessageBufferCount)
		matchRunner.matchState = simulation.AddPlayer(matchRunner.matchState, uint8(slot))
		return uint8(slot), matchRunner.outgoingMessageChannelsBySlot[slot], true
	}
	return 0, nil, false
}

// LeavePlayer unseats a player and closes its channel. A slot that is not joined is ignored.
func (matchRunner *MatchRunner) LeavePlayer(playerSlot uint8) {
	matchRunner.mutex.Lock()
	defer matchRunner.mutex.Unlock()
	if playerSlot >= simulation.PlayerSlotCount || !matchRunner.isJoinedBySlot[playerSlot] {
		return
	}
	matchRunner.isJoinedBySlot[playerSlot] = false
	matchRunner.playerInputStates[playerSlot] = playerInputState{}
	matchRunner.matchState = simulation.RemovePlayer(matchRunner.matchState, playerSlot)
	close(matchRunner.outgoingMessageChannelsBySlot[playerSlot])
	matchRunner.outgoingMessageChannelsBySlot[playerSlot] = nil
}

// QueuePlayerInput queues an input. Stale sequence numbers and unjoined slots are ignored.
// When the queue is full the oldest input is dropped.
func (matchRunner *MatchRunner) QueuePlayerInput(playerSlot uint8, playerInput simulation.PlayerInput) {
	matchRunner.mutex.Lock()
	defer matchRunner.mutex.Unlock()
	if playerSlot >= simulation.PlayerSlotCount || !matchRunner.isJoinedBySlot[playerSlot] {
		return
	}
	inputState := &matchRunner.playerInputStates[playerSlot]
	if playerInput.SequenceNumber <= inputState.lastQueuedSequenceNumber {
		return
	}
	inputState.lastQueuedSequenceNumber = playerInput.SequenceNumber
	if len(inputState.queuedPlayerInputs) >= MaximumQueuedInputCount {
		inputState.queuedPlayerInputs = inputState.queuedPlayerInputs[1:]
	}
	inputState.queuedPlayerInputs = append(inputState.queuedPlayerInputs, playerInput)
}

// StepTick advances the match one tick and sends the snapshot to every joined player.
func (matchRunner *MatchRunner) StepTick() {
	matchRunner.mutex.Lock()
	defer matchRunner.mutex.Unlock()

	var playerInputsBySlot [simulation.PlayerSlotCount][]simulation.PlayerInput
	var lastAppliedInputSequenceNumbersBySlot [simulation.PlayerSlotCount]uint32
	for slot := range matchRunner.playerInputStates {
		if !matchRunner.isJoinedBySlot[slot] {
			continue
		}
		playerInputsBySlot[slot] = takePlayerInputs(&matchRunner.playerInputStates[slot])
		lastAppliedInputSequenceNumbersBySlot[slot] = matchRunner.playerInputStates[slot].lastAppliedInputSequenceNumber
	}

	matchRunner.matchState = simulation.StepMatch(matchRunner.matchState, playerInputsBySlot)

	snapshotBytes := protocol.EncodeSnapshotMessage(protocol.NewSnapshotMessage(matchRunner.matchState, lastAppliedInputSequenceNumbersBySlot))
	for slot, outgoingMessageChannel := range matchRunner.outgoingMessageChannelsBySlot {
		if !matchRunner.isJoinedBySlot[slot] {
			continue
		}
		select {
		case outgoingMessageChannel <- snapshotBytes:
		default:
		}
	}
}

// takePlayerInputs picks the inputs to apply this tick: queued ones (two when
// backed up), else the last input reused, else an idle input once the reuse limit passes.
func takePlayerInputs(inputState *playerInputState) []simulation.PlayerInput {
	queuedInputCount := len(inputState.queuedPlayerInputs)
	if queuedInputCount > 0 {
		takeCount := 1
		if queuedInputCount > CatchUpQueuedInputCountThreshold {
			takeCount = 2
		}
		takenPlayerInputs := append([]simulation.PlayerInput(nil), inputState.queuedPlayerInputs[:takeCount]...)
		inputState.queuedPlayerInputs = inputState.queuedPlayerInputs[takeCount:]
		inputState.lastAppliedPlayerInput = takenPlayerInputs[takeCount-1]
		inputState.lastAppliedInputSequenceNumber = inputState.lastAppliedPlayerInput.SequenceNumber
		inputState.consecutiveInputReuseTickCount = 0
		return takenPlayerInputs
	}
	inputState.consecutiveInputReuseTickCount++
	reusedPlayerInput := inputState.lastAppliedPlayerInput
	if inputState.consecutiveInputReuseTickCount > MaximumInputReuseTickCount {
		reusedPlayerInput.MovementFlags = 0
		reusedPlayerInput.IsFireHeld = false
	}
	return []simulation.PlayerInput{reusedPlayerInput}
}

// RunTicks steps the match at the simulation tick rate until the context is done.
func (matchRunner *MatchRunner) RunTicks(ctx context.Context) {
	ticker := time.NewTicker(time.Second / simulation.TickCountPerSecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			matchRunner.StepTick()
		}
	}
}
