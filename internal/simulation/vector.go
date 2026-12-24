package simulation

import "math"

// Vector is a point or offset in world units.
type Vector struct{ X, Y float32 }

func (vector Vector) AddVector(other Vector) Vector {
	return Vector{vector.X + other.X, vector.Y + other.Y}
}
func (vector Vector) SubtractVector(other Vector) Vector {
	return Vector{vector.X - other.X, vector.Y - other.Y}
}

// ScaleByFactor multiplies both components. The explicit float32 conversions round each
// product, so an inlined add of the result cannot be fused into a multiply-add (as arm64 may),
// keeping server and client simulation bit-identical across architectures.
func (vector Vector) ScaleByFactor(factor float32) Vector {
	return Vector{float32(vector.X * factor), float32(vector.Y * factor)}
}

// LengthUnits is the Euclidean length. Squares of float32 values are exact in float64 and the
// explicit conversions stop fused multiply-add, so the result is the same on every architecture.
func (vector Vector) LengthUnits() float32 {
	xUnits, yUnits := float64(vector.X), float64(vector.Y)
	return float32(math.Sqrt(float64(xUnits*xUnits) + float64(yUnits*yUnits)))
}

// NormalizeToUnitLength returns a unit vector; a zero vector stays zero.
func (vector Vector) NormalizeToUnitLength() Vector {
	lengthUnits := vector.LengthUnits()
	if lengthUnits == 0 {
		return Vector{}
	}
	return vector.ScaleByFactor(1 / lengthUnits)
}

func VectorFromAngle(angleRadians float32) Vector {
	return Vector{
		X: float32(math.Cos(float64(angleRadians))),
		Y: float32(math.Sin(float64(angleRadians))),
	}
}
