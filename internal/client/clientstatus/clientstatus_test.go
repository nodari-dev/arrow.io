package clientstatus

import (
	"testing"

	"arrowio/internal/protocol"
	"arrowio/internal/simulation"
)

func newSnapshotMessageInPhase(phase simulation.Phase) protocol.SnapshotMessage {
	return protocol.SnapshotMessage{Phase: phase}
}

func TestStatusFromState(t *testing.T) {
	welcomed := ConnectionState{HasWelcome: true}
	testCases := []struct {
		name            string
		connectionState ConnectionState
		snapshotMessage protocol.SnapshotMessage
		hasSnapshot     bool
		want            string
	}{
		{"before welcome", ConnectionState{}, newSnapshotMessageInPhase(simulation.PhaseRound), true, "connecting"},
		{"welcome without snapshotMessage", welcomed, protocol.SnapshotMessage{}, false, "connecting"},
		{"rejected", ConnectionState{IsFull: true}, protocol.SnapshotMessage{}, false, "full"},
		{"disconnected", ConnectionState{HasWelcome: true, IsDisconnected: true}, newSnapshotMessageInPhase(simulation.PhaseRound), true, "disconnected"},
		{"full wins over disconnected", ConnectionState{IsFull: true, IsDisconnected: true}, protocol.SnapshotMessage{}, false, "full"},
		{"waiting", welcomed, newSnapshotMessageInPhase(simulation.PhaseWaiting), true, "waiting"},
		{"countdown", welcomed, newSnapshotMessageInPhase(simulation.PhaseCountdown), true, "countdown"},
		{"round", welcomed, newSnapshotMessageInPhase(simulation.PhaseRound), true, "round"},
		{"round over", welcomed, newSnapshotMessageInPhase(simulation.PhaseRoundOver), true, "round-over"},
		{"match over", welcomed, newSnapshotMessageInPhase(simulation.PhaseMatchOver), true, "match-over"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := StatusFromState(testCase.connectionState, testCase.snapshotMessage, testCase.hasSnapshot); got != testCase.want {
				t.Fatalf("status = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestCenterText(t *testing.T) {
	welcomed := ConnectionState{HasWelcome: true}
	newSnapshotMessageWithHealth := func(phase simulation.Phase, slotZeroHealthPointCount uint8, slotOneHealthPointCount uint8) protocol.SnapshotMessage {
		snapshotMessage := newSnapshotMessageInPhase(phase)
		snapshotMessage.Players[0].HealthPointCount = slotZeroHealthPointCount
		snapshotMessage.Players[1].HealthPointCount = slotOneHealthPointCount
		return snapshotMessage
	}
	matchOverSnapshotMessage := newSnapshotMessageInPhase(simulation.PhaseMatchOver)
	matchOverSnapshotMessage.Players[1].RoundWinCount = simulation.RoundWinCountToWinMatch
	newCountdownSnapshotMessage := func(remainingMilliseconds uint16) protocol.SnapshotMessage {
		snapshotMessage := newSnapshotMessageInPhase(simulation.PhaseCountdown)
		snapshotMessage.PhaseRemainingMilliseconds = remainingMilliseconds
		return snapshotMessage
	}
	testCases := []struct {
		name            string
		connectionState ConnectionState
		playerSlot      uint8
		snapshotMessage protocol.SnapshotMessage
		hasSnapshot     bool
		want            string
	}{
		{"full", ConnectionState{IsFull: true}, 0, protocol.SnapshotMessage{}, false, "Arena is full"},
		{"disconnected", ConnectionState{IsDisconnected: true}, 0, protocol.SnapshotMessage{}, false, "Disconnected - reload to rejoin"},
		{"no snapshotMessage", welcomed, 0, protocol.SnapshotMessage{}, false, ""},
		{"waiting", welcomed, 0, newSnapshotMessageInPhase(simulation.PhaseWaiting), true, "Waiting for opponent"},
		{"countdown 3000", welcomed, 0, newCountdownSnapshotMessage(3000), true, "3"},
		{"countdown 2001", welcomed, 0, newCountdownSnapshotMessage(2001), true, "3"},
		{"countdown 2000", welcomed, 0, newCountdownSnapshotMessage(2000), true, "2"},
		{"countdown 1", welcomed, 0, newCountdownSnapshotMessage(1), true, "1"},
		{"round has no text", welcomed, 0, newSnapshotMessageInPhase(simulation.PhaseRound), true, ""},
		{"own round win", welcomed, 0, newSnapshotMessageWithHealth(simulation.PhaseRoundOver, 40, 0), true, "You win the round"},
		{"opponent round win", welcomed, 0, newSnapshotMessageWithHealth(simulation.PhaseRoundOver, 0, 40), true, "Opponent wins the round"},
		{"round win as slot one", welcomed, 1, newSnapshotMessageWithHealth(simulation.PhaseRoundOver, 0, 40), true, "You win the round"},
		{"round draw", welcomed, 0, newSnapshotMessageWithHealth(simulation.PhaseRoundOver, 0, 0), true, "Draw"},
		{"own match win", welcomed, 1, matchOverSnapshotMessage, true, "You win the match"},
		{"opponent match win", welcomed, 0, matchOverSnapshotMessage, true, "Opponent wins the match"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := CenterText(testCase.connectionState, testCase.playerSlot, testCase.snapshotMessage, testCase.hasSnapshot); got != testCase.want {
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
