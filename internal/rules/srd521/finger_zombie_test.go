package srd521

import "testing"

func TestFingerOfDeathZombieObeysForGood(t *testing.T) {
	mark := ReadRises([]byte(`{"srd521_rises":{"caster_id":"wizard","cast_id":"cast","turn":"2:0","feet":30}}`))
	if mark == nil || mark.Turn != "2:0" || mark.Feet != 30 {
		t.Fatalf("%+v", mark)
	}
	for _, raw := range []string{`{}`, `{"srd521_rises":{"cast_id":"cast","feet":0}}`, `{"srd521_rises":{"caster_id":"wizard","cast_id":"cast","feet":-1}}`, `{"srd521_rises":{"caster_id":"wizard","cast_id":"cast","feet":0,"more":1}}`} {
		if ReadRises([]byte(raw)) != nil {
			t.Fatalf("%s is a mark", raw)
		}
	}
	s, m, err := mark.Zombie()
	if err != nil || m.Name != "Zombie" || !s.Raised() || !s.Forever() || !s.Controls("wizard", 1<<30) || s.Controls("bard", 0) {
		t.Fatalf("%+v, %+v, %v", s, m, err)
	}
	if _, err := s.Reassert("wizard", 0, 0); err == nil {
		t.Fatal("control that never ends is reasserted")
	}
	for _, change := range []func(*Summon){func(s *Summon) { s.ControlledUntil = 5 }, func(s *Summon) { s.Kind = SummonSkeleton }, func(s *Summon) { s.Type = "fey" }} {
		if bad := s; func() bool { change(&bad); return bad.Validate() == nil }() {
			t.Fatalf("%+v is valid", bad)
		}
	}
	for entry, want := range map[string]bool{"finger-of-death:attack": true, "finger-of-death:dodge": true, "finger-of-death:guard": false, "finger-of-death": false} {
		if _, _, ok := UndeadCommand(entry); ok != want {
			t.Fatalf("%s: %v", entry, ok)
		}
	}
	death := []byte(`{"srd521_death":{"profile":"death-v1","died_at":0,"cause":"risen"}}`)
	if !LeftNoBody(death) {
		t.Fatal("the body still lies there")
	}
}
