//go:build js && wasm

package main

import (
	"math"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

// connectionState is what the client knows about its link to the server.
type connectionState struct {
	hasWelcome     bool
	isFull         bool
	isDisconnected bool
}

func statusFromState(connection connectionState, latestSnapshot protocol.SnapshotMessage, hasSnapshot bool) string {
	switch {
	case connection.isFull:
		return "full"
	case connection.isDisconnected:
		return "disconnected"
	case !connection.hasWelcome || !hasSnapshot:
		return "connecting"
	}
	return phaseName(latestSnapshot.Phase)
}

func phaseName(phase simulation.Phase) string {
	switch phase {
	case simulation.PhaseWaiting:
		return "waiting"
	case simulation.PhaseCountdown:
		return "countdown"
	case simulation.PhaseRound:
		return "round"
	case simulation.PhaseRoundOver:
		return "round-over"
	case simulation.PhaseMatchOver:
		return "match-over"
	}
	return "unknown"
}

// centerText is the large message in the middle of the screen, or "" when none applies.
func centerText(connection connectionState, playerSlot uint8, latestSnapshot protocol.SnapshotMessage, hasSnapshot bool) string {
	switch {
	case connection.isFull:
		return "Arena is full"
	case connection.isDisconnected:
		return "Disconnected — reload to rejoin"
	case !hasSnapshot:
		return ""
	}
	switch latestSnapshot.Phase {
	case simulation.PhaseWaiting:
		return "Waiting for opponent"
	case simulation.PhaseCountdown:
		return countdownText(latestSnapshot.PhaseRemainingMilliseconds)
	case simulation.PhaseRoundOver:
		return roundOverText(playerSlot, latestSnapshot)
	case simulation.PhaseMatchOver:
		return matchOverText(playerSlot, latestSnapshot)
	}
	return ""
}

func countdownText(remainingMilliseconds uint16) string {
	remainingSeconds := int(math.Ceil(float64(remainingMilliseconds) / 1000))
	return string(rune('0' + min(remainingSeconds, 9)))
}

func roundOverText(playerSlot uint8, snapshot protocol.SnapshotMessage) string {
	ownIsAlive := snapshot.Players[playerSlot].HealthPointCount > 0
	opponentIsAlive := snapshot.Players[1-playerSlot].HealthPointCount > 0
	switch {
	case ownIsAlive && !opponentIsAlive:
		return "You win the round"
	case opponentIsAlive && !ownIsAlive:
		return "Opponent wins the round"
	}
	return "Draw"
}

func matchOverText(playerSlot uint8, snapshot protocol.SnapshotMessage) string {
	if snapshot.Players[playerSlot].RoundWinCount == simulation.RoundWinCountToWinMatch {
		return "You win the match"
	}
	return "Opponent wins the match"
}

// movementFlagsFromKeys packs the held direction keys into movement flags.
func movementFlagsFromKeys(isUpHeld bool, isDownHeld bool, isLeftHeld bool, isRightHeld bool) simulation.MovementFlags {
	var movementFlags simulation.MovementFlags
	if isUpHeld {
		movementFlags |= simulation.MovementFlagUp
	}
	if isDownHeld {
		movementFlags |= simulation.MovementFlagDown
	}
	if isLeftHeld {
		movementFlags |= simulation.MovementFlagLeft
	}
	if isRightHeld {
		movementFlags |= simulation.MovementFlagRight
	}
	return movementFlags
}
