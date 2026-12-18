# Hallucinatory Terrain

Use the authenticated GM route
`PUT /api/v1/campaigns/{campaign_id}/character/hallucinatory-terrain`.
Supply `actor_id` and either `placement` or `witness`. Staging is tied to
the current confirmed turn and campaign clock; preview is read-only.

- A placement names the caster's actual location and a stable `point_id`,
  a three-axis `minimum_corner_feet`, `cube_side_feet: 150`, explicit
  `distance_feet` within 300 and `clear_path: true`. Provide
  `actual_natural_terrain` matching that scene's recorded type, and a
  different `apparent_natural_terrain`. The bounded natural types are
  `field`, `pond`, `marsh`, `hill`, `gully`, and `meadow`.
- A witness names the exact live `cast_id` and `point_id`, the actual
  `creature_id` known to the caster, `location_id`, and the three-axis
  `witness_position_feet` in the same coordinate frame. Supply the
  adjudicated booleans `sees`, `hears`, and `smells` separately.
  Unknown creature or point data does not confer perception.

Use the ordinary Hallucinatory Terrain casting preview, or prepare it in
the trusted TUI with `/spell hallucinatory-terrain slot=4 1`. To view an
authorized witness's sensory impressions, choose the spell's witness option
or use `/spell hallucinatory-terrain:observe-terrain 1` and confirm. This
option costs no action, time or slot; it doesn't reveal actual terrain,
alter physical state, or qualify Study/disbelief. When two casts overlap,
the newer equally strong effect governs the witness's point.
