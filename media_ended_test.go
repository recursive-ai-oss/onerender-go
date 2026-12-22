package onerender

import "testing"

// A seek to the end leaves the element not ended; the host reporting the end
// of playback ends it, and a seek away or Play starts it over.
func TestMediaEndedFollowsPlayback(t *testing.T) {
	h := &fakeMedia{}
	p, id := mediaElPage(t, `<video id=m src="a.mp4" style="display:block"></video>`, h)
	m := p.MediaElement(id)
	s := h.players[0].req.Sink
	s.MetadataLoaded(10, 640, 360)
	s.ReadyStateChanged(MediaHaveEnoughData)
	m.SetCurrentTime(50)
	s.Seeked()
	if m.CurrentTime() != 10 || m.Ended() {
		t.Fatalf("after seeking to the end: time %v ended %v", m.CurrentTime(), m.Ended())
	}
	_ = m.Play()
	s.Ended()
	if !m.Ended() || !m.Paused() {
		t.Fatalf("after the host reported the end: ended %v paused %v", m.Ended(), m.Paused())
	}
	m.SetCurrentTime(3)
	if m.Ended() {
		t.Error("a seek away from the end left the element ended")
	}
	s.Seeked()
	_ = m.Play()
	s.Ended()
	_ = m.Play() // at the end: starts over
	if m.Ended() || m.CurrentTime() != 0 {
		t.Errorf("Play at the end: ended %v time %v", m.Ended(), m.CurrentTime())
	}
}
