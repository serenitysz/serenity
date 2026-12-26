package sample

// Zero and one, however they are written.
func spelled(x float64) (float64, int, float64) {
	return x*1.0 + 0.0 + 1e0 + .0, 0x0 + 0x1 + 0b1 + 00, 0x1p0
}
