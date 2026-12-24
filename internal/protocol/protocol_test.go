package protocol

import (
	"encoding/binary"
	"errors"
	"math"
	"reflect"
	"testing"

	"arrowio/internal/simulation"
)

func sampleSnapshotMessage(arrowCount int) SnapshotMessage {
	snapshotMessage := SnapshotMessage{
		TickNumber:                 123456,
		Phase:                      simulation.PhaseRound,
		PhaseRemainingMilliseconds: 4321,
		Players: [simulation.PlayerSlotCount]SnapshotPlayer{
			{IsPresent: true, Position: simulation.Vector{X: 10.5, Y: 20.25}, AimAngleRadians: 1.5, HealthPointCount: 80, RoundWinCount: 2, LastAppliedInputSequenceNumber: 77},
			{IsPresent: false, Position: simulation.Vector{X: 1200, Y: 700}, AimAngleRadians: -3, HealthPointCount: 100, RoundWinCount: 0, LastAppliedInputSequenceNumber: 4000000000},
		},
	}
	for arrowIndex := 0; arrowIndex < arrowCount; arrowIndex++ {
		snapshotMessage.Arrows = append(snapshotMessage.Arrows, SnapshotArrow{
			ArrowID:   uint32(arrowIndex + 1),
			OwnerSlot: uint8(arrowIndex % 2),
			Position:  simulation.Vector{X: float32(arrowIndex) * 3.5, Y: float32(arrowIndex) * -2.5},
			Velocity:  simulation.Vector{X: 720, Y: -360},
		})
	}
	return snapshotMessage
}

func TestInputMessageRoundTrip(t *testing.T) {
	playerInput := simulation.PlayerInput{SequenceNumber: 99, MovementFlags: simulation.MovementFlagUp | simulation.MovementFlagRight, AimAngleRadians: -2.25, IsFireHeld: true}
	decodedInput, err := DecodeInputMessage(EncodeInputMessage(playerInput))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decodedInput != playerInput {
		t.Fatalf("got %+v want %+v", decodedInput, playerInput)
	}
}

func TestInputMessageIsElevenBytes(t *testing.T) {
	messageBytes := EncodeInputMessage(simulation.PlayerInput{})
	if len(messageBytes) != 11 {
		t.Fatalf("length %d want 11", len(messageBytes))
	}
	if messageBytes[0] != MessageTypeInput {
		t.Fatalf("type %d", messageBytes[0])
	}
}

func TestWelcomeRejectedSnapshotRoundTrip(t *testing.T) {
	testCases := []struct {
		name          string
		serverMessage ServerMessage
		encoded       []byte
	}{
		{"welcome", WelcomeMessage{PlayerSlot: 1, TickCountPerSecond: 30}, EncodeWelcomeMessage(WelcomeMessage{PlayerSlot: 1, TickCountPerSecond: 30})},
		{"rejected", RejectedMessage{Reason: RejectedReasonFull}, EncodeRejectedMessage(RejectedMessage{Reason: RejectedReasonFull})},
		{"snapshot no arrows", sampleSnapshotMessage(0), EncodeSnapshotMessage(sampleSnapshotMessage(0))},
		{"snapshot ten arrows", sampleSnapshotMessage(10), EncodeSnapshotMessage(sampleSnapshotMessage(10))},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			decodedMessage, err := DecodeServerMessage(testCase.encoded)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !reflect.DeepEqual(decodedMessage, testCase.serverMessage) {
				t.Fatalf("got %+v want %+v", decodedMessage, testCase.serverMessage)
			}
		})
	}
}

func TestSnapshotMessageLength(t *testing.T) {
	if length := len(EncodeSnapshotMessage(sampleSnapshotMessage(2))); length != 8+2*19+2+2*21 {
		t.Fatalf("length %d", length)
	}
}

func TestDecodeInputMessageRejectsNonFiniteAimAngle(t *testing.T) {
	for _, aimAngleRadians := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		messageBytes := EncodeInputMessage(simulation.PlayerInput{AimAngleRadians: float32(aimAngleRadians)})
		if _, err := DecodeInputMessage(messageBytes); !errors.Is(err, ErrNonFiniteAimAngle) {
			t.Fatalf("angle %v: err %v", aimAngleRadians, err)
		}
	}
}

func TestDecodeInputMessageMasksUnknownMovementFlags(t *testing.T) {
	messageBytes := EncodeInputMessage(simulation.PlayerInput{})
	messageBytes[5] = 0xFF
	playerInput, err := DecodeInputMessage(messageBytes)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if playerInput.MovementFlags != 15 {
		t.Fatalf("flags %d", playerInput.MovementFlags)
	}
}

func TestDecodeRejectsTruncatedMessages(t *testing.T) {
	inputBytes := EncodeInputMessage(simulation.PlayerInput{SequenceNumber: 1})
	for prefixLength := 0; prefixLength < len(inputBytes); prefixLength++ {
		if _, err := DecodeInputMessage(inputBytes[:prefixLength]); !errors.Is(err, ErrMessageTruncated) {
			t.Fatalf("input prefix %d: %v", prefixLength, err)
		}
	}
	serverBytes := [][]byte{
		EncodeWelcomeMessage(WelcomeMessage{PlayerSlot: 1, TickCountPerSecond: 30}),
		EncodeRejectedMessage(RejectedMessage{Reason: RejectedReasonFull}),
		EncodeSnapshotMessage(sampleSnapshotMessage(3)),
	}
	for _, messageBytes := range serverBytes {
		for prefixLength := 0; prefixLength < len(messageBytes); prefixLength++ {
			if _, err := DecodeServerMessage(messageBytes[:prefixLength]); !errors.Is(err, ErrMessageTruncated) {
				t.Fatalf("type %d prefix %d: %v", messageBytes[0], prefixLength, err)
			}
		}
	}
}

func TestDecodeRejectsUnknownType(t *testing.T) {
	if _, err := DecodeServerMessage([]byte{99, 0, 0}); !errors.Is(err, ErrUnknownMessageType) {
		t.Fatalf("server: %v", err)
	}
	if _, err := DecodeServerMessage([]byte{}); !errors.Is(err, ErrMessageTruncated) {
		t.Fatalf("empty server: %v", err)
	}
	if _, err := DecodeInputMessage([]byte{99, 0, 0}); !errors.Is(err, ErrUnknownMessageType) {
		t.Fatalf("input: %v", err)
	}
	if _, err := DecodeInputMessage(nil); !errors.Is(err, ErrMessageTruncated) {
		t.Fatalf("empty input: %v", err)
	}
}

func TestDecodeRejectsTrailingBytes(t *testing.T) {
	if _, err := DecodeInputMessage(append(EncodeInputMessage(simulation.PlayerInput{}), 0)); !errors.Is(err, ErrTrailingBytes) {
		t.Fatalf("input: %v", err)
	}
	for _, messageBytes := range [][]byte{
		EncodeWelcomeMessage(WelcomeMessage{}),
		EncodeRejectedMessage(RejectedMessage{}),
		EncodeSnapshotMessage(sampleSnapshotMessage(1)),
	} {
		if _, err := DecodeServerMessage(append(messageBytes, 0)); !errors.Is(err, ErrTrailingBytes) {
			t.Fatalf("type %d: %v", messageBytes[0], err)
		}
	}
}

func TestDecodeSnapshotRejectsArrowCountBeyondPayload(t *testing.T) {
	messageBytes := EncodeSnapshotMessage(sampleSnapshotMessage(1))
	arrowCountOffset := 8 + 2*19
	binary.LittleEndian.PutUint16(messageBytes[arrowCountOffset:], math.MaxUint16)
	if _, err := DecodeServerMessage(messageBytes); !errors.Is(err, ErrMessageTruncated) {
		t.Fatalf("err %v", err)
	}
}

func TestDecodeTreatsNonZeroBooleanAsTrue(t *testing.T) {
	inputBytes := EncodeInputMessage(simulation.PlayerInput{})
	inputBytes[10] = 7
	playerInput, err := DecodeInputMessage(inputBytes)
	if err != nil || !playerInput.IsFireHeld {
		t.Fatalf("input %+v err %v", playerInput, err)
	}
}

func TestNewSnapshotMessageConvertsTicksToMilliseconds(t *testing.T) {
	matchState := simulation.NewMatchState()
	matchState.PhaseRemainingTickCount = 90
	snapshotMessage := NewSnapshotMessage(matchState, [simulation.PlayerSlotCount]uint32{5, 6})
	if snapshotMessage.PhaseRemainingMilliseconds != 3000 {
		t.Fatalf("got %d", snapshotMessage.PhaseRemainingMilliseconds)
	}
	if snapshotMessage.Players[1].LastAppliedInputSequenceNumber != 6 {
		t.Fatalf("sequence %d", snapshotMessage.Players[1].LastAppliedInputSequenceNumber)
	}
}

func TestNewSnapshotMessageClampsPhaseRemainingMilliseconds(t *testing.T) {
	matchState := simulation.NewMatchState()
	matchState.PhaseRemainingTickCount = 100000
	if got := NewSnapshotMessage(matchState, [simulation.PlayerSlotCount]uint32{}).PhaseRemainingMilliseconds; got != math.MaxUint16 {
		t.Fatalf("got %d", got)
	}
}

func TestNewSnapshotMessageCopiesPlayersAndArrows(t *testing.T) {
	matchState := simulation.NewMatchState()
	matchState = simulation.AddPlayer(matchState, 0)
	matchState.Arrows = []simulation.ArrowState{{ArrowID: 3, OwnerSlot: 1, Position: simulation.Vector{X: 1, Y: 2}, Velocity: simulation.Vector{X: 3, Y: 4}}}
	snapshotMessage := NewSnapshotMessage(matchState, [simulation.PlayerSlotCount]uint32{})
	if !snapshotMessage.Players[0].IsPresent || snapshotMessage.Players[0].HealthPointCount != simulation.MaximumHealthPointCount {
		t.Fatalf("player %+v", snapshotMessage.Players[0])
	}
	want := SnapshotArrow{ArrowID: 3, OwnerSlot: 1, Position: simulation.Vector{X: 1, Y: 2}, Velocity: simulation.Vector{X: 3, Y: 4}}
	if len(snapshotMessage.Arrows) != 1 || snapshotMessage.Arrows[0] != want {
		t.Fatalf("arrows %+v", snapshotMessage.Arrows)
	}
}
