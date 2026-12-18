package srd521

// SunburstDarknessRelation applies the pinned 60-foot Sunburst and 15-foot
// Darkness spheres (PDF pp. 122,167). A wholly contained Darkness can end
// without erasing any darkness beyond the burst; disjoint volumes are
// unchanged. Partial overlap requires an unimplemented clipped area owner.
func SunburstDarknessRelation(centers int) string {
	switch {
	case centers < 0:
		return ""
	case centers <= 45:
		return "contained"
	case centers >= 75:
		return "disjoint"
	default:
		return "partial"
	}
}
