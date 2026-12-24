// Package clientstatus holds the pure display and input helpers of the browser client.
package clientstatus

import (
	"math"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

// ConnectionState is what the client knows about its link to the server.
type ConnectionState struct {
	HasWelcome     bool
	IsFull         bool
	IsDisconnected bool
}

// StatusFromState maps client state to the value published as arrowioStatus.
func StatusFromState(connectionState ConnectionState, latestSnapshotMessage protocol.SnapshotMessage, hasSnapshot bool) string {
	switch {
	case connectionState.IsFull:
		return "full"
	case connectionState.IsDisconnected:
		return "disconnected"
	case !connectionState.HasWelcome || !hasSnapshot:
		return "connecting"
	}
	return PhaseName(latestSnapshotMessage.Phase)
}

// PhaseName is the status string of a phase.
func PhaseName(phase simulation.Phase) string {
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

// CenterText is the large message in the middle of the screen, or "" when none applies.
func CenterText(connectionState ConnectionState, playerSlot uint8, latestSnapshotMessage protocol.SnapshotMessage, hasSnapshot bool) string {
	switch {
	case connectionState.IsFull:
		return "Arena is full"
	case connectionState.IsDisconnected:
		return "Disconnected - reload to rejoin"
	case !hasSnapshot:
		return ""
	}
	switch latestSnapshotMessage.Phase {
	case simulation.PhaseWaiting:
		return "Waiting for opponent"
	case simulation.PhaseCountdown:
		return countdownText(latestSnapshotMessage.PhaseRemainingMilliseconds)
	case simulation.PhaseRoundOver:
		return roundOverText(playerSlot, latestSnapshotMessage)
	case simulation.PhaseMatchOver:
		return matchOverText(playerSlot, latestSnapshotMessage)
	}
	return ""
}

func countdownText(remainingMilliseconds uint16) string {
	remainingSeconds := int(math.Ceil(float64(remainingMilliseconds) / 1000))
	return string(rune('0' + min(remainingSeconds, 9)))
}

func roundOverText(playerSlot uint8, snapshotMessage protocol.SnapshotMessage) string {
	ownIsAlive := snapshotMessage.Players[playerSlot].HealthPointCount > 0
	opponentIsAlive := snapshotMessage.Players[1-playerSlot].HealthPointCount > 0
	switch {
	case ownIsAlive && !opponentIsAlive:
		return "You win the round"
	case opponentIsAlive && !ownIsAlive:
		return "Opponent wins the round"
	}
	return "Draw"
}

func matchOverText(playerSlot uint8, snapshotMessage protocol.SnapshotMessage) string {
	if snapshotMessage.Players[playerSlot].RoundWinCount == simulation.RoundWinCountToWinMatch {
		return "You win the match"
	}
	return "Opponent wins the match"
}

// MovementFlagsFromKeys packs the held direction keys into movement flags.
func MovementFlagsFromKeys(isUpHeld bool, isDownHeld bool, isLeftHeld bool, isRightHeld bool) simulation.MovementFlags {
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
