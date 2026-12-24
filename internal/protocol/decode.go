package protocol

import (
	"encoding/binary"
	"math"

	"arrowio/internal/simulation"
)

// byteReader reads little-endian values and remembers the first failure.
type byteReader struct {
	remainingBytes []byte
	err            error
}

func (messageByteReader *byteReader) takeBytes(byteCount int) []byte {
	if messageByteReader.err != nil {
		return nil
	}
	if len(messageByteReader.remainingBytes) < byteCount {
		messageByteReader.err = ErrMessageTruncated
		return nil
	}
	takenBytes := messageByteReader.remainingBytes[:byteCount]
	messageByteReader.remainingBytes = messageByteReader.remainingBytes[byteCount:]
	return takenBytes
}

func (messageByteReader *byteReader) readUint8() uint8 {
	if takenBytes := messageByteReader.takeBytes(1); takenBytes != nil {
		return takenBytes[0]
	}
	return 0
}

func (messageByteReader *byteReader) readBool() bool {
	return messageByteReader.readUint8() != 0
}

func (messageByteReader *byteReader) readUint16() uint16 {
	if takenBytes := messageByteReader.takeBytes(2); takenBytes != nil {
		return binary.LittleEndian.Uint16(takenBytes)
	}
	return 0
}

func (messageByteReader *byteReader) readUint32() uint32 {
	if takenBytes := messageByteReader.takeBytes(4); takenBytes != nil {
		return binary.LittleEndian.Uint32(takenBytes)
	}
	return 0
}

func (messageByteReader *byteReader) readFloat32() float32 {
	return math.Float32frombits(messageByteReader.readUint32())
}

func (messageByteReader *byteReader) readVector() simulation.Vector {
	xUnits := messageByteReader.readFloat32()
	yUnits := messageByteReader.readFloat32()
	return simulation.Vector{X: xUnits, Y: yUnits}
}

// checkNoTrailingBytes returns the first read error, or ErrTrailingBytes when bytes remain.
func (messageByteReader *byteReader) checkNoTrailingBytes() error {
	if messageByteReader.err != nil {
		return messageByteReader.err
	}
	if len(messageByteReader.remainingBytes) > 0 {
		return ErrTrailingBytes
	}
	return nil
}

// DecodeInputMessage parses a client input. Unknown movement flag bits are
// dropped and a non-finite aim angle is rejected.
func DecodeInputMessage(messageBytes []byte) (simulation.PlayerInput, error) {
	messageByteReader := byteReader{remainingBytes: messageBytes}
	messageType := messageByteReader.readUint8()
	if messageByteReader.err == nil && messageType != MessageTypeInput {
		return simulation.PlayerInput{}, ErrUnknownMessageType
	}
	playerInput := simulation.PlayerInput{
		SequenceNumber:  messageByteReader.readUint32(),
		MovementFlags:   simulation.MovementFlags(messageByteReader.readUint8()) & simulation.MovementFlagMask,
		AimAngleRadians: messageByteReader.readFloat32(),
		IsFireHeld:      messageByteReader.readBool(),
	}
	if err := messageByteReader.checkNoTrailingBytes(); err != nil {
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
	messageByteReader := byteReader{remainingBytes: messageBytes}
	messageType := messageByteReader.readUint8()
	if messageByteReader.err != nil {
		return nil, messageByteReader.err
	}
	switch messageType {
	case MessageTypeWelcome:
		welcomeMessage := WelcomeMessage{
			PlayerSlot:         messageByteReader.readUint8(),
			TickCountPerSecond: messageByteReader.readUint8(),
		}
		if err := messageByteReader.checkNoTrailingBytes(); err != nil {
			return nil, err
		}
		if welcomeMessage.PlayerSlot >= simulation.PlayerSlotCount {
			return nil, ErrInvalidPlayerSlot
		}
		return welcomeMessage, nil
	case MessageTypeRejected:
		rejectedMessage := RejectedMessage{Reason: messageByteReader.readUint8()}
		if err := messageByteReader.checkNoTrailingBytes(); err != nil {
			return nil, err
		}
		return rejectedMessage, nil
	case MessageTypeSnapshot:
		return decodeSnapshotMessage(&messageByteReader)
	default:
		return nil, ErrUnknownMessageType
	}
}

func decodeSnapshotMessage(messageByteReader *byteReader) (ServerMessage, error) {
	var snapshotMessage SnapshotMessage
	snapshotMessage.TickNumber = messageByteReader.readUint32()
	snapshotMessage.Phase = simulation.Phase(messageByteReader.readUint8())
	snapshotMessage.PhaseRemainingMilliseconds = messageByteReader.readUint16()
	for slot := range snapshotMessage.Players {
		snapshotMessage.Players[slot] = SnapshotPlayer{
			IsPresent:                      messageByteReader.readBool(),
			Position:                       messageByteReader.readVector(),
			AimAngleRadians:                messageByteReader.readFloat32(),
			HealthPointCount:               messageByteReader.readUint8(),
			RoundWinCount:                  messageByteReader.readUint8(),
			LastAppliedInputSequenceNumber: messageByteReader.readUint32(),
		}
	}
	arrowCount := int(messageByteReader.readUint16())
	if messageByteReader.err == nil && len(messageByteReader.remainingBytes) < arrowCount*snapshotArrowByteCount {
		return nil, ErrMessageTruncated
	}
	if arrowCount > 0 {
		snapshotMessage.Arrows = make([]SnapshotArrow, 0, arrowCount)
	}
	for range arrowCount {
		snapshotMessage.Arrows = append(snapshotMessage.Arrows, SnapshotArrow{
			ArrowID:   messageByteReader.readUint32(),
			OwnerSlot: messageByteReader.readUint8(),
			Position:  messageByteReader.readVector(),
			Velocity:  messageByteReader.readVector(),
		})
	}
	if err := messageByteReader.checkNoTrailingBytes(); err != nil {
		return nil, err
	}
	for _, snapshotArrow := range snapshotMessage.Arrows {
		if snapshotArrow.OwnerSlot >= simulation.PlayerSlotCount {
			return nil, ErrInvalidPlayerSlot
		}
	}
	return snapshotMessage, nil
}
