package sample

func fits(x float64) (float64, int64, int, float64) {
	var half = 2.0         // want `replace variable "half" with a constant in function "fits"`
	var step = 3           // want `replace variable "step" with a constant in function "fits"`
	var offset = 4         // want `replace variable "offset" with a constant in function "fits"`
	var factor float64 = 5 // want `replace variable "factor" with a constant in function "fits"`

	return x / half, int64(step), -offset + 1, factor * 2
}
