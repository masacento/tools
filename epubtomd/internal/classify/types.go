package classify

type Kind string

const (
	KindChapter   Kind = "chapter"
	KindFront     Kind = "front"
	KindBack      Kind = "back"
	KindSkip      Kind = "skip"
	KindMergePrev Kind = "merge_prev"
)

type RawChapter struct {
	Index    int
	Title    string
	Href     string // manifest href (relative to manifest dir)
	Order    int    // toc playOrder (0 if not in toc)
	HTML     string
	Markdown string
	Images   []ImageRef
}

type ImageRef struct {
	EpubPath string
	OutName  string
	Bytes    []byte
}

type ChapterStub struct {
	Index int    `json:"index"`
	Title string `json:"title"`
	Head  string `json:"head"`
}

type Decision struct {
	Index int
	Kind  Kind
	Title string
	Why   string
}
