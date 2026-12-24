package protocol

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"testing"

	"google.golang.org/protobuf/proto"

	"arrowio/internal/protocol/protocolpb"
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
		t.Fatalf("decoded %+v, expected %+v", decodedInput, playerInput)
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
				t.Fatalf("decoded %+v, expected %+v", decodedMessage, testCase.serverMessage)
			}
		})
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

func TestNewSnapshotMessageConvertsTicksToMilliseconds(t *testing.T) {
	matchState := simulation.NewMatchState()
	matchState.PhaseRemainingTickCount = 90
	snapshotMessage := NewSnapshotMessage(matchState, [simulation.PlayerSlotCount]uint32{5, 6})
	if snapshotMessage.PhaseRemainingMilliseconds != 3000 {
		t.Fatalf("phase remaining milliseconds %d", snapshotMessage.PhaseRemainingMilliseconds)
	}
	if snapshotMessage.Players[1].LastAppliedInputSequenceNumber != 6 {
		t.Fatalf("sequence %d", snapshotMessage.Players[1].LastAppliedInputSequenceNumber)
	}
}

func TestNewSnapshotMessageClampsPhaseRemainingMilliseconds(t *testing.T) {
	matchState := simulation.NewMatchState()
	matchState.PhaseRemainingTickCount = 100000
	if actualPhaseRemainingMilliseconds := NewSnapshotMessage(matchState, [simulation.PlayerSlotCount]uint32{}).PhaseRemainingMilliseconds; actualPhaseRemainingMilliseconds != math.MaxUint16 {
		t.Fatalf("phase remaining milliseconds %d", actualPhaseRemainingMilliseconds)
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
	expectedSnapshotArrow := SnapshotArrow{ArrowID: 3, OwnerSlot: 1, Position: simulation.Vector{X: 1, Y: 2}, Velocity: simulation.Vector{X: 3, Y: 4}}
	if len(snapshotMessage.Arrows) != 1 || snapshotMessage.Arrows[0] != expectedSnapshotArrow {
		t.Fatalf("arrows %+v", snapshotMessage.Arrows)
	}
}

func TestDecodeWelcomeRejectsInvalidPlayerSlot(t *testing.T) {
	messageBytes := EncodeWelcomeMessage(WelcomeMessage{PlayerSlot: simulation.PlayerSlotCount, TickCountPerSecond: 30})
	if _, err := DecodeServerMessage(messageBytes); !errors.Is(err, ErrInvalidPlayerSlot) {
		t.Fatalf("err %v", err)
	}
}

func TestDecodeSnapshotRejectsInvalidArrowOwnerSlot(t *testing.T) {
	snapshotMessage := sampleSnapshotMessage(1)
	snapshotMessage.Arrows[0].OwnerSlot = simulation.PlayerSlotCount
	if _, err := DecodeServerMessage(EncodeSnapshotMessage(snapshotMessage)); !errors.Is(err, ErrInvalidPlayerSlot) {
		t.Fatalf("err %v", err)
	}
}

func marshalProtobufMessageForTest(t *testing.T, message proto.Message) []byte {
	t.Helper()
	messageBytes, err := proto.Marshal(message)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return messageBytes
}

func serverEnvelopeBytes(t *testing.T, snapshotMessage *protocolpb.SnapshotMessage) []byte {
	t.Helper()
	return marshalProtobufMessageForTest(t, &protocolpb.ServerMessage{Message: &protocolpb.ServerMessage_Snapshot{Snapshot: snapshotMessage}})
}

func validSnapshotPlayers() []*protocolpb.SnapshotPlayer {
	return []*protocolpb.SnapshotPlayer{{IsPresent: true}, {}}
}

func TestDecodeInputMessageMasksUnknownMovementFlags(t *testing.T) {
	messageBytes := marshalProtobufMessageForTest(t, &protocolpb.ClientMessage{Message: &protocolpb.ClientMessage_Input{Input: &protocolpb.InputMessage{MovementFlags: 0xFF}}})
	playerInput, err := DecodeInputMessage(messageBytes)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if playerInput.MovementFlags != 15 {
		t.Fatalf("flags %d", playerInput.MovementFlags)
	}
}

func TestDecodeRejectsGarbageBytes(t *testing.T) {
	testCases := map[string][]byte{
		"nil":       nil,
		"0xFF x 10": bytes.Repeat([]byte{0xFF}, 10),
		"bad tag":   {0x07, 0x01, 0x02},
		"truncated": {0x0A, 0x20, 0x01},
	}
	for name, garbageBytes := range testCases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeServerMessage(garbageBytes); !errors.Is(err, ErrMalformedMessage) && !errors.Is(err, ErrUnknownMessageType) {
				t.Fatalf("server: %v", err)
			}
			if _, err := DecodeInputMessage(garbageBytes); !errors.Is(err, ErrMalformedMessage) && !errors.Is(err, ErrUnknownMessageType) {
				t.Fatalf("input: %v", err)
			}
		})
	}
	if _, err := DecodeServerMessage(bytes.Repeat([]byte{0xFF}, 10)); !errors.Is(err, ErrMalformedMessage) {
		t.Fatalf("expected ErrMalformedMessage, got %v", err)
	}
}

func TestDecodeRejectsEmptyEnvelope(t *testing.T) {
	if _, err := DecodeServerMessage(marshalProtobufMessageForTest(t, &protocolpb.ServerMessage{})); !errors.Is(err, ErrUnknownMessageType) {
		t.Fatalf("server: %v", err)
	}
	if _, err := DecodeInputMessage(marshalProtobufMessageForTest(t, &protocolpb.ClientMessage{})); !errors.Is(err, ErrUnknownMessageType) {
		t.Fatalf("client: %v", err)
	}
}

func TestDecodeInputMessageRejectsServerEnvelope(t *testing.T) {
	serverBytes := map[string][]byte{
		"welcome":  EncodeWelcomeMessage(WelcomeMessage{PlayerSlot: 1, TickCountPerSecond: 30}),
		"rejected": EncodeRejectedMessage(RejectedMessage{Reason: RejectedReasonFull}),
		"snapshot": EncodeSnapshotMessage(sampleSnapshotMessage(1)),
	}
	for name, messageBytes := range serverBytes {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeInputMessage(messageBytes); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestDecodeServerMessageRejectsInputEnvelope(t *testing.T) {
	inputBytes := EncodeInputMessage(simulation.PlayerInput{SequenceNumber: 1, MovementFlags: simulation.MovementFlagUp, IsFireHeld: true})
	if _, err := DecodeServerMessage(inputBytes); err == nil {
		t.Fatal("expected error")
	}
}

func TestDecodeSnapshotRejectsWrongPlayerCount(t *testing.T) {
	for _, playerCount := range []int{0, 1, 3} {
		snapshotMessage := &protocolpb.SnapshotMessage{Players: make([]*protocolpb.SnapshotPlayer, playerCount)}
		for index := range snapshotMessage.Players {
			snapshotMessage.Players[index] = &protocolpb.SnapshotPlayer{}
		}
		if _, err := DecodeServerMessage(serverEnvelopeBytes(t, snapshotMessage)); !errors.Is(err, ErrInvalidPlayerCount) {
			t.Fatalf("player count %d: %v", playerCount, err)
		}
	}
}

func TestDecodeSnapshotRejectsOutOfRangeValues(t *testing.T) {
	testCases := []struct {
		name          string
		mutate        func(snapshotMessage *protocolpb.SnapshotMessage)
		expectedError error
	}{
		{"health 256", func(snapshotMessage *protocolpb.SnapshotMessage) { snapshotMessage.Players[0].HealthPointCount = 256 }, ErrValueOutOfRange},
		{"round wins 256", func(snapshotMessage *protocolpb.SnapshotMessage) { snapshotMessage.Players[0].RoundWinCount = 256 }, ErrValueOutOfRange},
		{"phase ms 70000", func(snapshotMessage *protocolpb.SnapshotMessage) { snapshotMessage.PhaseRemainingMilliseconds = 70000 }, ErrValueOutOfRange},
		{"phase 9", func(snapshotMessage *protocolpb.SnapshotMessage) { snapshotMessage.Phase = 9 }, ErrValueOutOfRange},
		{"owner slot 2", func(snapshotMessage *protocolpb.SnapshotMessage) {
			snapshotMessage.Arrows = []*protocolpb.SnapshotArrow{{OwnerSlot: 2}}
		}, ErrInvalidPlayerSlot},
		{"owner slot 256", func(snapshotMessage *protocolpb.SnapshotMessage) {
			snapshotMessage.Arrows = []*protocolpb.SnapshotArrow{{OwnerSlot: 256}}
		}, ErrValueOutOfRange},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			snapshotMessage := &protocolpb.SnapshotMessage{Players: validSnapshotPlayers()}
			testCase.mutate(snapshotMessage)
			if _, err := DecodeServerMessage(serverEnvelopeBytes(t, snapshotMessage)); !errors.Is(err, testCase.expectedError) {
				t.Fatalf("err %v, expected %v", err, testCase.expectedError)
			}
		})
	}
}

func TestDecodeWelcomeAndRejectedRejectOutOfRangeValues(t *testing.T) {
	welcomeBytes := marshalProtobufMessageForTest(t, &protocolpb.ServerMessage{Message: &protocolpb.ServerMessage_Welcome{Welcome: &protocolpb.WelcomeMessage{TickCountPerSecond: 256}}})
	if _, err := DecodeServerMessage(welcomeBytes); !errors.Is(err, ErrValueOutOfRange) {
		t.Fatalf("welcome: %v", err)
	}
	rejectedBytes := marshalProtobufMessageForTest(t, &protocolpb.ServerMessage{Message: &protocolpb.ServerMessage_Rejected{Rejected: &protocolpb.RejectedMessage{Reason: 9}}})
	if _, err := DecodeServerMessage(rejectedBytes); !errors.Is(err, ErrValueOutOfRange) {
		t.Fatalf("rejected: %v", err)
	}
}

func TestDecodeSnapshotTreatsMissingVectorAsZero(t *testing.T) {
	snapshotMessage := &protocolpb.SnapshotMessage{
		Players: []*protocolpb.SnapshotPlayer{{IsPresent: true}, {}},
		Arrows:  []*protocolpb.SnapshotArrow{{ArrowId: 1}},
	}
	decodedMessage, err := DecodeServerMessage(serverEnvelopeBytes(t, snapshotMessage))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	decodedSnapshotMessage := decodedMessage.(SnapshotMessage)
	if decodedSnapshotMessage.Players[0].Position != (simulation.Vector{}) || decodedSnapshotMessage.Arrows[0].Position != (simulation.Vector{}) || decodedSnapshotMessage.Arrows[0].Velocity != (simulation.Vector{}) {
		t.Fatalf("decoded %+v", decodedSnapshotMessage)
	}
}

func TestEncodedInputMessageFitsReadLimit(t *testing.T) {
	const readLimitByteCount = 256
	messageBytes := EncodeInputMessage(simulation.PlayerInput{SequenceNumber: math.MaxUint32, MovementFlags: simulation.MovementFlagMask, AimAngleRadians: -math.MaxFloat32, IsFireHeld: true})
	if len(messageBytes) > readLimitByteCount {
		t.Fatalf("length %d exceeds %d", len(messageBytes), readLimitByteCount)
	}
}
