package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestNotices(t *testing.T) {
	wall, sound := uuid.New(), uuid.New()
	rex, bones := uuid.New(), uuid.New()
	e := &Encounter{}
	e.Notice(Notice{Cast: wall, Foe: rex, DC: 15, Does: srd521.NoticeStudies})
	e.Notice(Notice{Cast: wall, Foe: bones, DC: 15, Does: srd521.NoticeIgnores})
	e.Notice(Notice{Cast: sound, Foe: bones, DC: 15, Does: srd521.NoticeHeeds})
	before := e.Notices

	if n := e.NoticeOf(rex); n == nil || n.Cast != wall || n.Does != srd521.NoticeStudies {
		t.Fatalf("Rex: %+v", n)
	}
	if n := e.NoticeOf(bones); n == nil || n.Cast != sound {
		t.Fatalf("Bones: %+v", n)
	}
	if e.Public().Notices != nil {
		t.Fatal("the player reads what enemies are about to do")
	}

	// A new answer about the same illusion takes the place of the old one.
	e.Notice(Notice{Cast: wall, Foe: rex, DC: 15, Does: srd521.NoticeTouches})
	if n := e.NoticeOf(rex); len(e.Notices) != 2 || n.Does != srd521.NoticeTouches || before[0].Does != srd521.NoticeStudies {
		t.Fatalf("now %+v, before %+v", e.Notices, before)
	}
	e.NoticeOf(rex).Does = ""
	if e.NoticeOf(rex) != nil || !e.Noticed(wall, rex) || e.Noticed(sound, bones) {
		t.Fatalf("after its turn: %+v", e.Notices)
	}
	e.ForgetNotices(wall)
	if e.Noticed(wall, rex) || len(e.Notices) != 1 {
		t.Fatalf("after the wall: %+v", e.Notices)
	}
}
