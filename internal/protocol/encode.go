package protocol

import (
	"google.golang.org/protobuf/proto"

	"arrowio/internal/protocol/protocolpb"
	"arrowio/internal/simulation"
)

func newProtobufVector(vector simulation.Vector) *protocolpb.Vector {
	return &protocolpb.Vector{X: vector.X, Y: vector.Y}
}

// marshalMessage panics on failure: the envelopes hold only scalars and
// nested messages, which proto.Marshal always accepts.
func marshalMessage(message proto.Message) []byte {
	messageBytes, err := proto.Marshal(message)
	if err != nil {
		panic(err)
	}
	return messageBytes
}

func marshalServerMessage(serverMessage *protocolpb.ServerMessage) []byte {
	return marshalMessage(serverMessage)
}

func EncodeInputMessage(playerInput simulation.PlayerInput) []byte {
	return marshalMessage(&protocolpb.ClientMessage{Message: &protocolpb.ClientMessage_Input{Input: &protocolpb.InputMessage{
		SequenceNumber:  playerInput.SequenceNumber,
		MovementFlags:   uint32(playerInput.MovementFlags),
		AimAngleRadians: playerInput.AimAngleRadians,
		IsFireHeld:      playerInput.IsFireHeld,
	}}})
}

func EncodeWelcomeMessage(welcomeMessage WelcomeMessage) []byte {
	return marshalServerMessage(&protocolpb.ServerMessage{Message: &protocolpb.ServerMessage_Welcome{Welcome: &protocolpb.WelcomeMessage{
		PlayerSlot:         uint32(welcomeMessage.PlayerSlot),
		TickCountPerSecond: uint32(welcomeMessage.TickCountPerSecond),
	}}})
}

func EncodeRejectedMessage(rejectedMessage RejectedMessage) []byte {
	return marshalServerMessage(&protocolpb.ServerMessage{Message: &protocolpb.ServerMessage_Rejected{Rejected: &protocolpb.RejectedMessage{
		Reason: protocolpb.RejectedReason(rejectedMessage.Reason),
	}}})
}

func EncodeSnapshotMessage(snapshotMessage SnapshotMessage) []byte {
	snapshotPlayers := make([]*protocolpb.SnapshotPlayer, 0, len(snapshotMessage.Players))
	for _, snapshotPlayer := range snapshotMessage.Players {
		snapshotPlayers = append(snapshotPlayers, &protocolpb.SnapshotPlayer{
			IsPresent:                      snapshotPlayer.IsPresent,
			Position:                       newProtobufVector(snapshotPlayer.Position),
			AimAngleRadians:                snapshotPlayer.AimAngleRadians,
			HealthPointCount:               uint32(snapshotPlayer.HealthPointCount),
			RoundWinCount:                  uint32(snapshotPlayer.RoundWinCount),
			LastAppliedInputSequenceNumber: snapshotPlayer.LastAppliedInputSequenceNumber,
		})
	}
	snapshotArrows := make([]*protocolpb.SnapshotArrow, 0, len(snapshotMessage.Arrows))
	for _, snapshotArrow := range snapshotMessage.Arrows {
		snapshotArrows = append(snapshotArrows, &protocolpb.SnapshotArrow{
			ArrowId:   snapshotArrow.ArrowID,
			OwnerSlot: uint32(snapshotArrow.OwnerSlot),
			Position:  newProtobufVector(snapshotArrow.Position),
			Velocity:  newProtobufVector(snapshotArrow.Velocity),
		})
	}
	return marshalServerMessage(&protocolpb.ServerMessage{Message: &protocolpb.ServerMessage_Snapshot{Snapshot: &protocolpb.SnapshotMessage{
		TickNumber:                 snapshotMessage.TickNumber,
		Phase:                      protocolpb.Phase(snapshotMessage.Phase),
		PhaseRemainingMilliseconds: uint32(snapshotMessage.PhaseRemainingMilliseconds),
		Players:                    snapshotPlayers,
		Arrows:                     snapshotArrows,
	}}})
}
