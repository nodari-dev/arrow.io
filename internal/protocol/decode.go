package protocol

import (
	"encoding/binary"
	"math"

	"arrowio/internal/simulation"
)

// messageReader reads little-endian values and remembers the first failure.
type messageReader struct {
	remainingBytes []byte
	err            error
}

func (messageReader *messageReader) take(byteCount int) []byte {
	if messageReader.err != nil {
		return nil
	}
	if len(messageReader.remainingBytes) < byteCount {
		messageReader.err = ErrMessageTruncated
		return nil
	}
	takenBytes := messageReader.remainingBytes[:byteCount]
	messageReader.remainingBytes = messageReader.remainingBytes[byteCount:]
	return takenBytes
}

func (messageReader *messageReader) readUint8() uint8 {
	if takenBytes := messageReader.take(1); takenBytes != nil {
		return takenBytes[0]
	}
	return 0
}

func (messageReader *messageReader) readBool() bool {
	return messageReader.readUint8() != 0
}

func (messageReader *messageReader) readUint16() uint16 {
	if takenBytes := messageReader.take(2); takenBytes != nil {
		return binary.LittleEndian.Uint16(takenBytes)
	}
	return 0
}

func (messageReader *messageReader) readUint32() uint32 {
	if takenBytes := messageReader.take(4); takenBytes != nil {
		return binary.LittleEndian.Uint32(takenBytes)
	}
	return 0
}

func (messageReader *messageReader) readFloat32() float32 {
	return math.Float32frombits(messageReader.readUint32())
}

func (messageReader *messageReader) readVector() simulation.Vector {
	x := messageReader.readFloat32()
	y := messageReader.readFloat32()
	return simulation.Vector{X: x, Y: y}
}

// finish returns the first read error, or ErrTrailingBytes when bytes remain.
func (messageReader *messageReader) finish() error {
	if messageReader.err != nil {
		return messageReader.err
	}
	if len(messageReader.remainingBytes) > 0 {
		return ErrTrailingBytes
	}
	return nil
}

// DecodeInputMessage parses a client input. Unknown movement flag bits are
// dropped and a non-finite aim angle is rejected.
func DecodeInputMessage(messageBytes []byte) (simulation.PlayerInput, error) {
	messageReader := messageReader{remainingBytes: messageBytes}
	messageType := messageReader.readUint8()
	if messageReader.err == nil && messageType != MessageTypeInput {
		return simulation.PlayerInput{}, ErrUnknownMessageType
	}
	playerInput := simulation.PlayerInput{
		SequenceNumber:  messageReader.readUint32(),
		MovementFlags:   simulation.MovementFlags(messageReader.readUint8()) & simulation.MovementFlagMask,
		AimAngleRadians: messageReader.readFloat32(),
		IsFireHeld:      messageReader.readBool(),
	}
	if err := messageReader.finish(); err != nil {
		return simulation.PlayerInput{}, err
	}
	aimAngleRadians := float64(playerInput.AimAngleRadians)
	if math.IsNaN(aimAngleRadians) || math.IsInf(aimAngleRadians, 0) {
		return simulation.PlayerInput{}, ErrNonFiniteAimAngle
	}
	return playerInput, nil
}

// DecodeServerMessage parses a welcome, rejected or snapshot message and
// returns it as a value type.
func DecodeServerMessage(messageBytes []byte) (ServerMessage, error) {
	messageReader := messageReader{remainingBytes: messageBytes}
	messageType := messageReader.readUint8()
	if messageReader.err != nil {
		return nil, messageReader.err
	}
	switch messageType {
	case MessageTypeWelcome:
		welcomeMessage := WelcomeMessage{
			PlayerSlot:         messageReader.readUint8(),
			TickCountPerSecond: messageReader.readUint8(),
		}
		if err := messageReader.finish(); err != nil {
			return nil, err
		}
		return welcomeMessage, nil
	case MessageTypeRejected:
		rejectedMessage := RejectedMessage{Reason: messageReader.readUint8()}
		if err := messageReader.finish(); err != nil {
			return nil, err
		}
		return rejectedMessage, nil
	case MessageTypeSnapshot:
		return decodeSnapshotMessage(&messageReader)
	default:
		return nil, ErrUnknownMessageType
	}
}

func decodeSnapshotMessage(messageReader *messageReader) (ServerMessage, error) {
	var snapshotMessage SnapshotMessage
	snapshotMessage.TickNumber = messageReader.readUint32()
	snapshotMessage.Phase = simulation.Phase(messageReader.readUint8())
	snapshotMessage.PhaseRemainingMilliseconds = messageReader.readUint16()
	for slot := range snapshotMessage.Players {
		snapshotMessage.Players[slot] = SnapshotPlayer{
			IsPresent:                      messageReader.readBool(),
			Position:                       messageReader.readVector(),
			AimAngleRadians:                messageReader.readFloat32(),
			HealthPointCount:               messageReader.readUint8(),
			RoundWinCount:                  messageReader.readUint8(),
			LastAppliedInputSequenceNumber: messageReader.readUint32(),
		}
	}
	arrowCount := int(messageReader.readUint16())
	if messageReader.err == nil && len(messageReader.remainingBytes) < arrowCount*snapshotArrowByteCount {
		return nil, ErrMessageTruncated
	}
	if arrowCount > 0 {
		snapshotMessage.Arrows = make([]SnapshotArrow, 0, arrowCount)
	}
	for range arrowCount {
		snapshotMessage.Arrows = append(snapshotMessage.Arrows, SnapshotArrow{
			ArrowID:   messageReader.readUint32(),
			OwnerSlot: messageReader.readUint8(),
			Position:  messageReader.readVector(),
			Velocity:  messageReader.readVector(),
		})
	}
	if err := messageReader.finish(); err != nil {
		return nil, err
	}
	return snapshotMessage, nil
}
