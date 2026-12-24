package clientstatus

import (
	"testing"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

func snapshotInPhase(phase simulation.Phase) protocol.SnapshotMessage {
	return protocol.SnapshotMessage{Phase: phase}
}

func TestStatusFromState(t *testing.T) {
	welcomed := ConnectionState{HasWelcome: true}
	testCases := []struct {
		name            string
		connectionState ConnectionState
		snapshot        protocol.SnapshotMessage
		hasSnapshot     bool
		want            string
	}{
		{"before welcome", ConnectionState{}, snapshotInPhase(simulation.PhaseRound), true, "connecting"},
		{"welcome without snapshot", welcomed, protocol.SnapshotMessage{}, false, "connecting"},
		{"rejected", ConnectionState{IsFull: true}, protocol.SnapshotMessage{}, false, "full"},
		{"disconnected", ConnectionState{HasWelcome: true, IsDisconnected: true}, snapshotInPhase(simulation.PhaseRound), true, "disconnected"},
		{"full wins over disconnected", ConnectionState{IsFull: true, IsDisconnected: true}, protocol.SnapshotMessage{}, false, "full"},
		{"waiting", welcomed, snapshotInPhase(simulation.PhaseWaiting), true, "waiting"},
		{"countdown", welcomed, snapshotInPhase(simulation.PhaseCountdown), true, "countdown"},
		{"round", welcomed, snapshotInPhase(simulation.PhaseRound), true, "round"},
		{"round over", welcomed, snapshotInPhase(simulation.PhaseRoundOver), true, "round-over"},
		{"match over", welcomed, snapshotInPhase(simulation.PhaseMatchOver), true, "match-over"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := StatusFromState(testCase.connectionState, testCase.snapshot, testCase.hasSnapshot); got != testCase.want {
				t.Fatalf("status = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestCenterText(t *testing.T) {
	welcomed := ConnectionState{HasWelcome: true}
	withHealth := func(phase simulation.Phase, slotZeroHealth uint8, slotOneHealth uint8) protocol.SnapshotMessage {
		snapshot := snapshotInPhase(phase)
		snapshot.Players[0].HealthPointCount = slotZeroHealth
		snapshot.Players[1].HealthPointCount = slotOneHealth
		return snapshot
	}
	matchOver := snapshotInPhase(simulation.PhaseMatchOver)
	matchOver.Players[1].RoundWinCount = simulation.RoundWinCountToWinMatch
	countdown := func(remainingMilliseconds uint16) protocol.SnapshotMessage {
		snapshot := snapshotInPhase(simulation.PhaseCountdown)
		snapshot.PhaseRemainingMilliseconds = remainingMilliseconds
		return snapshot
	}
	testCases := []struct {
		name            string
		connectionState ConnectionState
		playerSlot      uint8
		snapshot        protocol.SnapshotMessage
		hasSnapshot     bool
		want            string
	}{
		{"full", ConnectionState{IsFull: true}, 0, protocol.SnapshotMessage{}, false, "Arena is full"},
		{"disconnected", ConnectionState{IsDisconnected: true}, 0, protocol.SnapshotMessage{}, false, "Disconnected - reload to rejoin"},
		{"no snapshot", welcomed, 0, protocol.SnapshotMessage{}, false, ""},
		{"waiting", welcomed, 0, snapshotInPhase(simulation.PhaseWaiting), true, "Waiting for opponent"},
		{"countdown 3000", welcomed, 0, countdown(3000), true, "3"},
		{"countdown 2001", welcomed, 0, countdown(2001), true, "3"},
		{"countdown 2000", welcomed, 0, countdown(2000), true, "2"},
		{"countdown 1", welcomed, 0, countdown(1), true, "1"},
		{"round has no text", welcomed, 0, snapshotInPhase(simulation.PhaseRound), true, ""},
		{"own round win", welcomed, 0, withHealth(simulation.PhaseRoundOver, 40, 0), true, "You win the round"},
		{"opponent round win", welcomed, 0, withHealth(simulation.PhaseRoundOver, 0, 40), true, "Opponent wins the round"},
		{"round win as slot one", welcomed, 1, withHealth(simulation.PhaseRoundOver, 0, 40), true, "You win the round"},
		{"round draw", welcomed, 0, withHealth(simulation.PhaseRoundOver, 0, 0), true, "Draw"},
		{"own match win", welcomed, 1, matchOver, true, "You win the match"},
		{"opponent match win", welcomed, 0, matchOver, true, "Opponent wins the match"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := CenterText(testCase.connectionState, testCase.playerSlot, testCase.snapshot, testCase.hasSnapshot); got != testCase.want {
				t.Fatalf("text = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestMovementFlagsFromKeys(t *testing.T) {
	if got := MovementFlagsFromKeys(false, false, false, false); got != 0 {
		t.Fatalf("flags = %d, want 0", got)
	}
	want := simulation.MovementFlagUp | simulation.MovementFlagRight
	if got := MovementFlagsFromKeys(true, false, false, true); got != want {
		t.Fatalf("flags = %d, want %d", got, want)
	}
}
