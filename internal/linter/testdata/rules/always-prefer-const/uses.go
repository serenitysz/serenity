package sample

// A constant would not compile in these: Go computes constant expressions when it compiles.
func dividedByZero(x float64) (float64, int) {
	var zero = 0.0
	var none = 0

	return x / zero, 7 % none
}

func truncated() int {
	var ratio = 1.5

	return int(ratio)
}

func overflows() (uint8, uint8, int8) {
	var high uint8 = 200
	var wide = 300
	var low int8 = 100

	return high + 100, uint8(wide), low * 2
}

func negated(add func(a, b uint64) uint64) uint64 {
	var bias uint64 = 0x43e0000000000000

	return add(bias, -bias)
}

var divisor = 0

func divided(n int) int { return n / divisor }
