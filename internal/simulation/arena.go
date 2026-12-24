package simulation

// Rectangle is an axis-aligned box in world units.
type Rectangle struct{ Minimum, Maximum Vector }

// OverlapsCircle reports whether a circle intersects the rectangle's interior.
func (rectangle Rectangle) OverlapsCircle(center Vector, radiusUnits float32) bool {
	closestXUnits := min(max(center.X, rectangle.Minimum.X), rectangle.Maximum.X)
	closestYUnits := min(max(center.Y, rectangle.Minimum.Y), rectangle.Maximum.Y)
	offset := Vector{center.X - closestXUnits, center.Y - closestYUnits}
	// The float32 conversions round each square so the sum is never fused into a multiply-add.
	return float32(offset.X*offset.X)+float32(offset.Y*offset.Y) < float32(radiusUnits*radiusUnits)
}

// ArenaWalls is mirror-symmetric around X = WorldWidthUnits / 2.
var ArenaWalls = []Rectangle{
	{Vector{600, 300}, Vector{680, 420}},
	{Vector{280, 140}, Vector{320, 300}},
	{Vector{280, 420}, Vector{320, 580}},
	{Vector{960, 140}, Vector{1000, 300}},
	{Vector{960, 420}, Vector{1000, 580}},
}

var SpawnPositions = [PlayerSlotCount]Vector{{100, 360}, {1180, 360}}
