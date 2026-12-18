package srd521

const (
	PrecipitationSource = prefix + "gameplay-toolbox/heavy-precipitation"
	HeavyRain           = "heavy-rain"
	HeavySnow           = "heavy-snow"
	ClearPrecipitation  = "clear"
)

func HeavyPrecipitation(mode string) bool { return mode == HeavyRain || mode == HeavySnow }
func PrecipitationPerception(mode string) PerceptionSource {
	return PerceptionSource{Label: mode, SourceID: PrecipitationSource, Effect: PerceptionDisadvantage}
}
