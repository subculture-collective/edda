# Summon Dragon manifestation (#1437)

The isolated Draconic Sorcerer uses their existing Draconic Spells grant, a spell slot and their own 500+ GP dragon-engraved object (item identity dragon-engraved-object). The object is retained; Dragon Companion casting is not enabled.

The authenticated campaign owner records current occupancy with PUT /api/v1/campaigns/{id}/character/summon-dragon. Provide actor_id and a placement object with location_id, point_id, minimum_corner_feet (three scene coordinates), cube_side_feet=10, distance_feet=0–60, visible=true, clear_path=true, and unoccupied=true. The GM certifies the whole Large footprint, not just its center. Existing spirits in overlapping cubes block a cast. A change of clock or turn invalidates the ruling.

Cast with the web spell action or /spell summon-dragon slot=6 1, then /confirm-spell or /cancel-spell. Confirmation creates one real NPC linked to the exact Concentration. AC is 14 plus slot, HP is 50 plus 10 per slot above level 5, and proficiency is the caster's current bonus. Combat participation, commands, defenses, attacks and movement are not qualified by this leaf.

Adapted from SRD 5.2.1 p. 166 under CC BY 4.0; see the repository attribution.
