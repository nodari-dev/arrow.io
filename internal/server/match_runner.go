// Package server runs the authoritative match and talks to clients.
package server

import (
	"context"
	"sync"
	"time"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

// Input queue and outgoing buffer tuning.
const (
	// MaximumQueuedInputCount is the per-player input queue cap; the oldest input is dropped beyond it.
	MaximumQueuedInputCount = 4
	// CatchUpQueuedInputCountThreshold is the queue length above which a tick may apply two inputs.
	CatchUpQueuedInputCountThreshold = 2
	// MaximumOwedCatchUpTickCount caps how many reused or idle ticks can later be repaid with a
	// second input, so a long wait (for example in the waiting phase) cannot bank a speed boost.
	MaximumOwedCatchUpTickCount = MaximumQueuedInputCount
	// MaximumInputReuseTickCount is how many consecutive ticks the last input is replayed before idling.
	MaximumInputReuseTickCount = 15
	// OutgoingMessageBufferCount is the per-player outgoing channel capacity.
	OutgoingMessageBufferCount = 8
)

// playerInputState is the per-slot input bookkeeping.
type playerInputState struct {
	queuedPlayerInputs             []simulation.PlayerInput
	lastQueuedSequenceNumber       uint32
	lastAppliedPlayerInput         simulation.PlayerInput
	lastAppliedInputSequenceNumber uint32
	consecutiveInputReuseTickCount int
	// owedCatchUpTickCount is how many ticks reused or idled for lack of a queued input and are not yet repaid.
	owedCatchUpTickCount int
}

// MatchRunner owns the match state and advances it one tick at a time.
type MatchRunner struct {
	mutex                         sync.Mutex
	matchState                    simulation.MatchState
	isJoinedBySlot                [simulation.PlayerSlotCount]bool
	playerInputStates             [simulation.PlayerSlotCount]playerInputState
	outgoingMessageChannelsBySlot [simulation.PlayerSlotCount]chan []byte
}

// NewMatchRunner returns a runner with an empty waiting match.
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
	slotPlayerInputState := &matchRunner.playerInputStates[playerSlot]
	if playerInput.SequenceNumber <= slotPlayerInputState.lastQueuedSequenceNumber {
		return
	}
	slotPlayerInputState.lastQueuedSequenceNumber = playerInput.SequenceNumber
	if len(slotPlayerInputState.queuedPlayerInputs) >= MaximumQueuedInputCount {
		slotPlayerInputState.queuedPlayerInputs = slotPlayerInputState.queuedPlayerInputs[1:]
	}
	slotPlayerInputState.queuedPlayerInputs = append(slotPlayerInputState.queuedPlayerInputs, playerInput)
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

// takePlayerInputs picks the inputs to apply this tick: one queued input, else the last
// input reused, else an idle input once the reuse limit passes. A second queued input is
// applied only when the queue is backed up and an earlier tick was reused or idled, so
// catch-up repays missed ticks and a client sending faster than the tick rate gains no speed.
func takePlayerInputs(slotPlayerInputState *playerInputState) []simulation.PlayerInput {
	queuedInputCount := len(slotPlayerInputState.queuedPlayerInputs)
	if queuedInputCount > 0 {
		takenPlayerInputCount := 1
		if queuedInputCount > CatchUpQueuedInputCountThreshold && slotPlayerInputState.owedCatchUpTickCount > 0 {
			takenPlayerInputCount = 2
			slotPlayerInputState.owedCatchUpTickCount--
		}
		takenPlayerInputs := append([]simulation.PlayerInput(nil), slotPlayerInputState.queuedPlayerInputs[:takenPlayerInputCount]...)
		slotPlayerInputState.queuedPlayerInputs = slotPlayerInputState.queuedPlayerInputs[takenPlayerInputCount:]
		slotPlayerInputState.lastAppliedPlayerInput = takenPlayerInputs[takenPlayerInputCount-1]
		slotPlayerInputState.lastAppliedInputSequenceNumber = slotPlayerInputState.lastAppliedPlayerInput.SequenceNumber
		slotPlayerInputState.consecutiveInputReuseTickCount = 0
		return takenPlayerInputs
	}
	slotPlayerInputState.consecutiveInputReuseTickCount++
	slotPlayerInputState.owedCatchUpTickCount = min(slotPlayerInputState.owedCatchUpTickCount+1, MaximumOwedCatchUpTickCount)
	reusedPlayerInput := slotPlayerInputState.lastAppliedPlayerInput
	if slotPlayerInputState.consecutiveInputReuseTickCount > MaximumInputReuseTickCount {
		reusedPlayerInput.MovementFlags = 0
		reusedPlayerInput.IsFireHeld = false
	}
	return []simulation.PlayerInput{reusedPlayerInput}
}

// RunTicks steps the match at the simulation tick rate until the context is done.
func (matchRunner *MatchRunner) RunTicks(tickContext context.Context) {
	ticker := time.NewTicker(time.Second / simulation.TickCountPerSecond)
	defer ticker.Stop()
	for {
		select {
		case <-tickContext.Done():
			return
		case <-ticker.C:
			matchRunner.StepTick()
		}
	}
}
