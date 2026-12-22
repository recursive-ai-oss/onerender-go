package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onerender"
)

// A host that plays a video: the page asks the host to open the resource, the
// host reports what it knows through the sink, and the page lays the video
// out at the frame's size and fires the media events in order.
type videoHost struct{ sink *onerender.MediaSink }

type videoPlayer struct{}

func (videoPlayer) Play()                                 { fmt.Println("host: play") }
func (videoPlayer) Pause()                                { fmt.Println("host: pause") }
func (videoPlayer) Seek(s float64)                        { fmt.Println("host: seek", s) }
func (videoPlayer) SetVolume(float64)                     {}
func (videoPlayer) SetMuted(bool)                         {}
func (videoPlayer) SetPlaybackRate(float64)               {}
func (videoPlayer) Close()                                {}
func (h *videoHost) CanPlayType(string) onerender.CanPlay { return onerender.CanPlayMaybe }
func (h *videoHost) Open(r onerender.MediaRequest) (onerender.MediaPlayer, error) {
	fmt.Println("host: open", r.URL)
	h.sink = r.Sink
	return videoPlayer{}, nil
}

func ExamplePage_SetMediaHost() {
	page := examplePage(`<body style="margin:0"><video id=v src="clip.mp4" controls style="display:block"></video>`, 800, 600)
	v := exampleNode(page, "v")
	for _, typ := range []string{"loadedmetadata", "canplay", "play", "playing", "seeking", "seeked", "ended"} {
		page.AddEventListener(v, typ, func(e *onerender.Event) { fmt.Println("event:", e.Type) }, onerender.ListenerOptions{})
	}
	host := &videoHost{}
	page.SetMediaHost(host)

	// The host knows the video's size and length once it has read the header.
	host.sink.MetadataLoaded(10, 640, 360)
	host.sink.ReadyStateChanged(onerender.MediaHaveEnoughData)
	r, _ := page.BoundingClientRect(v)
	fmt.Println("size:", r.W, r.H)

	media := page.MediaElement(v)
	_ = media.Play()
	media.SetCurrentTime(4)
	host.sink.Seeked()
	host.sink.Ended()
	fmt.Println("ended:", media.Ended())
	// Output:
	// host: open clip.mp4
	// event: loadedmetadata
	// event: canplay
	// size: 640 360
	// event: play
	// event: playing
	// host: play
	// event: seeking
	// host: seek 4
	// event: seeked
	// event: ended
	// ended: true
}
