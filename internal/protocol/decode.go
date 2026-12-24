package protocol

import (
	"fmt"
	"math"

	"google.golang.org/protobuf/proto"

	"arrowio/internal/protocol/protocolpb"
	"arrowio/internal/simulation"
)

func newSimulationVector(protobufVector *protocolpb.Vector) simulation.Vector {
	return simulation.Vector{X: protobufVector.GetX(), Y: protobufVector.GetY()}
}

func narrowToUint8(value uint32) (uint8, error) {
	if value > math.MaxUint8 {
		return 0, ErrValueOutOfRange
	}
	return uint8(value), nil
}

// DecodeInputMessage parses a client input. Unknown movement flag bits are
// dropped and a non-finite aim angle is rejected.
func DecodeInputMessage(messageBytes []byte) (simulation.PlayerInput, error) {
	var clientMessage protocolpb.ClientMessage
	if err := proto.Unmarshal(messageBytes, &clientMessage); err != nil {
		return simulation.PlayerInput{}, fmt.Errorf("%w: %w", ErrMalformedMessage, err)
	}
	inputMessage := clientMessage.GetInput()
	if inputMessage == nil {
		return simulation.PlayerInput{}, ErrUnknownMessageType
	}
	aimAngleRadians := float64(inputMessage.GetAimAngleRadians())
	if math.IsNaN(aimAngleRadians) || math.IsInf(aimAngleRadians, 0) {
		return simulation.PlayerInput{}, ErrNonFiniteAimAngle
	}
	return simulation.PlayerInput{
		SequenceNumber:  inputMessage.GetSequenceNumber(),
		MovementFlags:   simulation.MovementFlags(inputMessage.GetMovementFlags()) & simulation.MovementFlagMask,
		AimAngleRadians: inputMessage.GetAimAngleRadians(),
		IsFireHeld:      inputMessage.GetIsFireHeld(),
	}, nil
}

// DecodeServerMessage parses a welcome, rejected or snapshot message and
// returns it as a value type.
func DecodeServerMessage(messageBytes []byte) (ServerMessage, error) {
	var serverMessage protocolpb.ServerMessage
	if err := proto.Unmarshal(messageBytes, &serverMessage); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMalformedMessage, err)
	}
	switch message := serverMessage.GetMessage().(type) {
	case *protocolpb.ServerMessage_Welcome:
		return decodeWelcomeMessage(message.Welcome)
	case *protocolpb.ServerMessage_Rejected:
		return decodeRejectedMessage(message.Rejected)
	case *protocolpb.ServerMessage_Snapshot:
		return decodeSnapshotMessage(message.Snapshot)
	default:
		return nil, ErrUnknownMessageType
	}
}

func decodePlayerSlot(slotValue uint32) (uint8, error) {
	playerSlot, err := narrowToUint8(slotValue)
	if err != nil {
		return 0, err
	}
	if playerSlot >= simulation.PlayerSlotCount {
		return 0, ErrInvalidPlayerSlot
	}
	return playerSlot, nil
}

func decodeWelcomeMessage(welcomeMessage *protocolpb.WelcomeMessage) (ServerMessage, error) {
	playerSlot, err := decodePlayerSlot(welcomeMessage.GetPlayerSlot())
	if err != nil {
		return nil, err
	}
	tickCountPerSecond, err := narrowToUint8(welcomeMessage.GetTickCountPerSecond())
	if err != nil {
		return nil, err
	}
	return WelcomeMessage{PlayerSlot: playerSlot, TickCountPerSecond: tickCountPerSecond}, nil
}

func decodeRejectedMessage(rejectedMessage *protocolpb.RejectedMessage) (ServerMessage, error) {
	rejectedReason := rejectedMessage.GetReason()
	if _, isKnown := protocolpb.RejectedReason_name[int32(rejectedReason)]; !isKnown {
		return nil, ErrValueOutOfRange
	}
	return RejectedMessage{Reason: uint8(rejectedReason)}, nil
}

func decodeSnapshotMessage(snapshotMessage *protocolpb.SnapshotMessage) (ServerMessage, error) {
	if len(snapshotMessage.GetPlayers()) != simulation.PlayerSlotCount {
		return nil, ErrInvalidPlayerCount
	}
	if _, isKnown := protocolpb.Phase_name[int32(snapshotMessage.GetPhase())]; !isKnown {
		return nil, ErrValueOutOfRange
	}
	if snapshotMessage.GetPhaseRemainingMilliseconds() > maximumPhaseRemainingMilliseconds {
		return nil, ErrValueOutOfRange
	}
	decodedSnapshotMessage := SnapshotMessage{
		TickNumber:                 snapshotMessage.GetTickNumber(),
		Phase:                      simulation.Phase(snapshotMessage.GetPhase()),
		PhaseRemainingMilliseconds: uint16(snapshotMessage.GetPhaseRemainingMilliseconds()),
	}
	for slot, protobufPlayer := range snapshotMessage.GetPlayers() {
		healthPointCount, err := narrowToUint8(protobufPlayer.GetHealthPointCount())
		if err != nil {
			return nil, err
		}
		roundWinCount, err := narrowToUint8(protobufPlayer.GetRoundWinCount())
		if err != nil {
			return nil, err
		}
		decodedSnapshotMessage.Players[slot] = SnapshotPlayer{
			IsPresent:                      protobufPlayer.GetIsPresent(),
			Position:                       newSimulationVector(protobufPlayer.GetPosition()),
			AimAngleRadians:                protobufPlayer.GetAimAngleRadians(),
			HealthPointCount:               healthPointCount,
			RoundWinCount:                  roundWinCount,
			LastAppliedInputSequenceNumber: protobufPlayer.GetLastAppliedInputSequenceNumber(),
		}
	}
	if arrowCount := len(snapshotMessage.GetArrows()); arrowCount > 0 {
		decodedSnapshotMessage.Arrows = make([]SnapshotArrow, 0, arrowCount)
	}
	for _, protobufArrow := range snapshotMessage.GetArrows() {
		ownerSlot, err := decodePlayerSlot(protobufArrow.GetOwnerSlot())
		if err != nil {
			return nil, err
		}
		decodedSnapshotMessage.Arrows = append(decodedSnapshotMessage.Arrows, SnapshotArrow{
			ArrowID:   protobufArrow.GetArrowId(),
			OwnerSlot: ownerSlot,
			Position:  newSimulationVector(protobufArrow.GetPosition()),
			Velocity:  newSimulationVector(protobufArrow.GetVelocity()),
		})
	}
	return decodedSnapshotMessage, nil
}
