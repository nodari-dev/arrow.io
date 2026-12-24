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

func (vector Vector) ScaleByFactor(factor float32) Vector {
	return Vector{vector.X * factor, vector.Y * factor}
}

func (vector Vector) LengthUnits() float32 {
	return float32(math.Hypot(float64(vector.X), float64(vector.Y)))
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
