package srd521

const (
	HighAltitudeSource         = prefix + "gameplay-toolbox/high-altitude"
	HighAltitudeFeet           = 10000
	NativeAltitudeFeet         = 20000
	AltitudeAcclimationSeconds = 30 * TravelCalendarSeconds
)

// AltitudeAcclimated qualifies only a continuous actual residence interval at
// the declared elevation. The native exception permits acclimation; it does
// not assert that an individual has already spent the required time there.
func AltitudeAcclimated(feet, elapsed int, native bool) bool {
	return feet >= HighAltitudeFeet && elapsed >= AltitudeAcclimationSeconds && (feet <= NativeAltitudeFeet || native)
}

func AltitudeTravelMultiplier(feet, elapsed int, native bool) int {
	if feet >= HighAltitudeFeet && !AltitudeAcclimated(feet, elapsed, native) {
		return 2
	}
	return 1
}
