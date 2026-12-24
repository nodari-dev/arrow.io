package protocol

import (
	"encoding/binary"
	"math"

	"arrowio/internal/simulation"
)

func appendBool(messageBytes []byte, isTrue bool) []byte {
	if isTrue {
		return append(messageBytes, 1)
	}
	return append(messageBytes, 0)
}

func appendFloat32(messageBytes []byte, float32Value float32) []byte {
	return binary.LittleEndian.AppendUint32(messageBytes, math.Float32bits(float32Value))
}

func appendVector(messageBytes []byte, vector simulation.Vector) []byte {
	return appendFloat32(appendFloat32(messageBytes, vector.X), vector.Y)
}

func EncodeInputMessage(playerInput simulation.PlayerInput) []byte {
	messageBytes := make([]byte, 0, inputMessageByteCount)
	messageBytes = append(messageBytes, MessageTypeInput)
	messageBytes = binary.LittleEndian.AppendUint32(messageBytes, playerInput.SequenceNumber)
	messageBytes = append(messageBytes, byte(playerInput.MovementFlags))
	messageBytes = appendFloat32(messageBytes, playerInput.AimAngleRadians)
	return appendBool(messageBytes, playerInput.IsFireHeld)
}

func EncodeWelcomeMessage(welcomeMessage WelcomeMessage) []byte {
	return []byte{MessageTypeWelcome, welcomeMessage.PlayerSlot, welcomeMessage.TickCountPerSecond}
}

func EncodeRejectedMessage(rejectedMessage RejectedMessage) []byte {
	return []byte{MessageTypeRejected, rejectedMessage.Reason}
}

func EncodeSnapshotMessage(snapshotMessage SnapshotMessage) []byte {
	byteCount := snapshotHeaderByteCount + simulation.PlayerSlotCount*snapshotPlayerByteCount +
		snapshotArrowCountByteCount + len(snapshotMessage.Arrows)*snapshotArrowByteCount
	messageBytes := make([]byte, 0, byteCount)
	messageBytes = append(messageBytes, MessageTypeSnapshot)
	messageBytes = binary.LittleEndian.AppendUint32(messageBytes, snapshotMessage.TickNumber)
	messageBytes = append(messageBytes, byte(snapshotMessage.Phase))
	messageBytes = binary.LittleEndian.AppendUint16(messageBytes, snapshotMessage.PhaseRemainingMilliseconds)
	for _, snapshotPlayer := range snapshotMessage.Players {
		messageBytes = appendBool(messageBytes, snapshotPlayer.IsPresent)
		messageBytes = appendVector(messageBytes, snapshotPlayer.Position)
		messageBytes = appendFloat32(messageBytes, snapshotPlayer.AimAngleRadians)
		messageBytes = append(messageBytes, snapshotPlayer.HealthPointCount, snapshotPlayer.RoundWinCount)
		messageBytes = binary.LittleEndian.AppendUint32(messageBytes, snapshotPlayer.LastAppliedInputSequenceNumber)
	}
	messageBytes = binary.LittleEndian.AppendUint16(messageBytes, uint16(len(snapshotMessage.Arrows)))
	for _, snapshotArrow := range snapshotMessage.Arrows {
		messageBytes = binary.LittleEndian.AppendUint32(messageBytes, snapshotArrow.ArrowID)
		messageBytes = append(messageBytes, snapshotArrow.OwnerSlot)
		messageBytes = appendVector(messageBytes, snapshotArrow.Position)
		messageBytes = appendVector(messageBytes, snapshotArrow.Velocity)
	}
	return messageBytes
}
