//declscope:core

// WHY: judge.go はマージできるかの判定。本文の書き換えを混ぜると、判定の性質の試験の対象が広がる
package pulls

import (
	"encoding/binary"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
)

type VideoState string

const (
	VideoNone     VideoState = "none"
	VideoAttached VideoState = "attached"
	VideoPartial  VideoState = "partial"
	VideoBroken   VideoState = "broken"
)

// WHY: 行の数だけでは、自分の行が出ないときに他人の行を自分の行と取り違える
type VideoEdit struct {
	id   string
	mine bool
}

func NewVideoEdit(id string, mine bool) VideoEdit { return VideoEdit{id: id, mine: mine} }

// WHY: boardview.PullDetail は画面へ返す控えで、足すと編集の履歴まで画面に出る
type VideoBody struct {
	text, head   string
	state        State
	private      bool
	edits        []VideoEdit
	historyKnown bool
}

// WHY: edits が nil は履歴を読めなかった印。空の並びにすると、直しが無いと言い切ってしまう
func NewVideoBody(text, head string, state State, private bool, edits []VideoEdit) VideoBody {
	return VideoBody{text: text, head: head, state: state, private: private, edits: slices.Clone(edits), historyKnown: edits != nil}
}

func (b VideoBody) Text() string { return b.text }

func (b VideoBody) Head() string { return b.head }

func (b VideoBody) Closed() bool { return b.state == StateClosed }

func (b VideoBody) Private() bool { return b.private }

type VideoResult string

const (
	VideoDone      VideoResult = "done"
	VideoHalfway   VideoResult = "partial"
	VideoUnchanged VideoResult = "unchanged"
	VideoUnknown   VideoResult = "unknown"
)

type VideoOthers string

const (
	VideoAlone     VideoOthers = ""
	VideoEdited    VideoOthers = "edited"
	VideoUnchecked VideoOthers = "unchecked"
)

type VideoRefusal string

const (
	VideoAccepted   VideoRefusal = ""
	VideoNotMP4     VideoRefusal = "notMp4"
	VideoEmpty      VideoRefusal = "empty"
	VideoTooLarge   VideoRefusal = "tooLarge"
	VideoMarksBad   VideoRefusal = "broken"
	VideoClosed     VideoRefusal = "closed"
	VideoOldGH      VideoRefusal = "oldGh"
	VideoBusy       VideoRefusal = "busy"
	VideoUnreadable VideoRefusal = "unreadable"
	VideoNoPick     VideoRefusal = "noPick"
	VideoNowPublic  VideoRefusal = "nowPublic"
	VideoChanged    VideoRefusal = "changed"
)

// WHY: 超える物を通すと、GitHub に断られるまで長く上げ続ける
const VideoSizeLimit int64 = 100 << 20

const (
	videoPrefix = "<!-- loop-board:video:"
	videoEnd    = videoPrefix + "end -->"
	videoAsset  = "https://github.com/user-attachments/assets/"
	// WHY: 先頭の4バイトは箱の長さで毎回違うので、比べると本物の MP4 も断る
	videoBoxAt   = 4
	videoBrandAt = 8
	videoHead    = 12
	fenceRun     = 3
	boxHead      = 8
	boxLongHead  = 16
)

var videoStart = regexp.MustCompile(`^<!-- loop-board:video:start head=[0-9a-f]+ -->$`)

// WHY: ftyp は画像や音声や QuickTime でも使うので、MP4 の動画の形の名だけを通す
var videoBrands = []string{"isom", "iso2", "iso3", "iso4", "iso5", "iso6", "mp41", "mp42", "avc1", "dash", "M4V ", "MSNV", "mmp4"}

func CheckVideoFile(size int64, start []byte) VideoRefusal {
	switch {
	case size <= 0:
		return VideoEmpty
	case size > VideoSizeLimit:
		return VideoTooLarge
	case len(start) < videoHead || string(start[videoBoxAt:videoBrandAt]) != "ftyp" || !slices.Contains(videoBrands, string(start[videoBrandAt:videoHead])):
		return VideoNotMP4
	}
	return VideoAccepted
}

// WHY: 先頭の形だけでは途中で切れたファイルも通るので、箱が末尾まで揃い moov があるかを見る
func WholeMP4(size int64, file io.ReaderAt) bool {
	moov := false
	head := make([]byte, boxLongHead)
	for at := int64(0); at < size; {
		read, _ := file.ReadAt(head, at) // WHY: 末尾の短い読みは誤りになるので、読めた長さで決める
		if read < boxHead {
			return false
		}
		length, least := int64(binary.BigEndian.Uint32(head)), int64(boxHead)
		switch {
		case length == 0:
			length = size - at
		case length == 1 && read == boxLongHead:
			length, least = int64(binary.BigEndian.Uint64(head[boxHead:])&math.MaxInt64), boxLongHead
		}
		if length < least || length > size-at {
			return false
		}
		moov = moov || string(head[videoBoxAt:videoBrandAt]) == "moov"
		at += length
	}
	return moov
}

// WHY: 別の人の動画と取り違えないよう、目印の間を丸ごと比べる。改行の違いは比べない
func VideoMarked(body string) string {
	state, block := findVideo(body)
	if state != VideoAttached {
		return ""
	}
	return strings.ReplaceAll(body[block.first.begin:block.last.end], "\r\n", "\n")
}

// WHY: head と見出しまで同じでないと、今回送った物とは言えない
func SameUpload(sent, after, file string) bool {
	state, url := VideoIn(after)
	return state == VideoAttached && VideoMarked(after) == strings.Replace(VideoMarked(sent), "![]("+file+")", url, 1)
}

// WHY: begin と after は行の改行まで、end は改行の手前。差し替えで改行を変えないように分ける
type videoLine struct {
	text              string
	begin, end, after int
}

type videoBlock struct {
	first, last videoLine
	inside      []string
}

func VideoIn(body string) (VideoState, string) {
	state, block := findVideo(body)
	if state != VideoAttached {
		return state, ""
	}
	blank := func(i int) bool { return i < 0 || i >= len(block.inside) || strings.TrimSpace(block.inside[i]) == "" }
	for i, line := range block.inside {
		url := strings.TrimSpace(line)
		if strings.HasPrefix(url, videoAsset) && !strings.ContainsAny(url, " \t") && blank(i-1) && blank(i+1) {
			return VideoAttached, url
		}
	}
	return VideoPartial, ""
}

// WHY: 目印の外は1バイトも変えないので、本文を組み直さず位置で切り貼りする
func WithVideo(body, head, heading, file string) (string, bool) {
	state, block := findVideo(body)
	if state == VideoBroken {
		return body, false
	}
	eol := "\n"
	if strings.Contains(body, "\r\n") {
		eol = "\r\n"
	}
	made := strings.Join([]string{videoPrefix + "start" + " head=" + head + " -->", "## " + heading, "", "![](" + file + ")", "", videoEnd}, eol)
	if state == VideoNone {
		return made + eol + body, true
	}
	return body[:block.first.begin] + made + body[block.last.end:], true
}

func WithoutVideo(body string) (string, bool) {
	state, block := findVideo(body)
	switch state {
	case VideoBroken:
		return body, false
	case VideoNone:
		return body, true
	}
	return body[:block.first.begin] + body[block.last.after:], true
}

// WHY: 1組あれば VideoAttached を返す。URL があるかは VideoIn が見る
func findVideo(body string) (VideoState, videoBlock) {
	var starts, ends []videoLine
	var inside []string
	fence := ""
	for _, line := range videoLines(body) {
		if len(starts) == 1 && len(ends) == 0 {
			inside = append(inside, line.text)
		}
		if run, rest := fenceOf(line.text); run != "" {
			switch {
			case fence == "" && (run[0] != '`' || !strings.Contains(rest, "`")):
				fence = run
				continue
			case fence != "" && strings.HasPrefix(run, fence) && strings.TrimSpace(rest) == "":
				fence = ""
				continue
			}
		}
		if fence != "" || !strings.HasPrefix(line.text, videoPrefix) {
			continue
		}
		switch mark := strings.TrimRight(line.text, " \t"); {
		case mark == videoEnd:
			ends = append(ends, line)
			if len(inside) > 0 {
				inside = inside[:len(inside)-1]
			}
		case videoStart.MatchString(mark):
			starts = append(starts, line)
		default:
			return VideoBroken, videoBlock{}
		}
	}
	switch {
	case len(starts) == 0 && len(ends) == 0:
		return VideoNone, videoBlock{}
	case len(starts) != 1 || len(ends) != 1 || ends[0].begin < starts[0].begin:
		return VideoBroken, videoBlock{}
	}
	return VideoAttached, videoBlock{first: starts[0], last: ends[0], inside: inside}
}

func videoLines(body string) []videoLine {
	var lines []videoLine
	for at := 0; at < len(body); {
		after := len(body)
		if i := strings.IndexByte(body[at:], '\n'); i >= 0 {
			after = at + i + 1
		}
		text := strings.TrimRight(body[at:after], "\r\n")
		lines = append(lines, videoLine{text: text, begin: at, end: at + len(text), after: after})
		at = after
	}
	return lines
}

// WHY: 字下げ4つからはコードの囲みでなくなるので、3つまでだけを囲みと読む
func fenceOf(line string) (run, rest string) {
	text := strings.TrimLeft(line, " ")
	if len(line)-len(text) > fenceRun || text == "" || (text[0] != '`' && text[0] != '~') {
		return "", ""
	}
	rest = strings.TrimLeft(text, text[:1])
	if run = text[:len(text)-len(rest)]; len(run) < fenceRun {
		return "", ""
	}
	return run, rest
}

func VideoResultOf(done, changed bool, after VideoState) VideoResult {
	switch {
	case done:
		return VideoDone
	case after == VideoPartial && changed:
		return VideoHalfway
	}
	return VideoUnchanged
}

// WHY: 本文の比べでは、読んでから書くまでに入って上書きした直しに気づけないので、履歴の行を数える
func OtherEdits(before, after VideoBody, wrote bool) VideoOthers {
	if !before.historyKnown || !after.historyKnown {
		return VideoUnchecked
	}
	mine, theirs := newEdits(before, after)
	own := 0
	if wrote {
		own = 1
	}
	switch {
	case theirs > 0 || mine > own:
		return VideoEdited
	case mine < own:
		return VideoUnchecked
	}
	return VideoAlone
}

// WHY: gh が失敗で終わったときは、履歴に自分の行も他人の行も無ければ、どちらとも言い切れない
func OwnWrite(before, after VideoBody) (wrote, sure bool) {
	if !before.historyKnown || !after.historyKnown {
		return false, false
	}
	mine, theirs := newEdits(before, after)
	return mine > 0, mine > 0 || theirs > 0
}

func newEdits(before, after VideoBody) (mine, theirs int) {
	for _, edit := range after.edits {
		switch {
		case slices.ContainsFunc(before.edits, func(old VideoEdit) bool { return old.id == edit.id }):
		case edit.mine:
			mine++
		default:
			theirs++
		}
	}
	return mine, theirs
}
