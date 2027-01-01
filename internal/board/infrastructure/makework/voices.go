//declscope:core

package makework

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/board/infrastructure/source"
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/record/infrastructure/oslock"
)

const (
	voiceList  = "list.json"
	voiceLimit = 2 * time.Minute
	// WHY: 理由を残し続けると、直した後も作り直さない
	failedKept = domain.Span(time.Minute / time.Millisecond)
)

type Voice struct {
	Speaker string `json:"speaker"`
	Name    string `json:"name"`
	License string `json:"license"`
}

type VoiceList struct {
	Engine string  `json:"engine"`
	Voices []Voice `json:"voices"`
}

// WHY: Path も Failed も空なら、準備している
type Sample struct{ Path, Failed string }

// WHY: voice.ts は失敗の理由も標準出力の JSON で返す
func (s *Studio) voiceTool(ctx context.Context, into any, args ...string) error {
	plugin, err := s.plugin()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, voiceLimit)
	defer cancel()
	cmd := bounded.GroupCommand(ctx, "node", append([]string{filepath.Join(plugin, "tools", "voice.ts")}, args...)...)
	cmd.Env = append(os.Environ(), "TTS_URL="+s.engineURL)
	out, runErr := cmd.Output()
	var reply struct {
		OK    bool `json:"ok"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(out, &reply); err != nil || !reply.OK {
		why := errors.Join(errors.New(reply.Error.Message), runErr)
		return message.Errorf("声を作れない: %w", "cannot make the voice: %w", why)
	}
	if err := json.Unmarshal(out, into); err != nil {
		return message.Errorf("声の返事を読めない: %w", "cannot read the voice reply: %w", err)
	}
	return nil
}

// WHY: 様子の読みは繰り返すので、控えだけを返す。エンジンに聞くと、読むたびに node が起きる
func (s *Studio) KeptVoices() VoiceList {
	var list VoiceList
	raw, err := os.ReadFile(filepath.Join(s.voices, voiceList))
	if err != nil || json.Unmarshal(raw, &list) != nil {
		return VoiceList{}
	}
	return list
}

func (s *Studio) voiceFolder() error {
	if err := os.MkdirAll(s.voices, ownerOnly); err != nil {
		return message.Errorf("声の控えのフォルダを作れない: %w", "cannot create the voice folder: %w", err)
	}
	return nil
}

// WHY: エンジンが止まっていても声を選べるように、動いていた時の一覧を控える
func (s *Studio) Voices(ctx context.Context) (VoiceList, error) {
	if !s.engineUp(ctx) {
		return s.KeptVoices(), nil
	}
	var list VoiceList
	if err := s.voiceTool(ctx, &list, "list", "--json"); err != nil {
		return s.KeptVoices(), err
	}
	if err := s.voiceFolder(); err != nil {
		return list, err
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return list, message.Errorf("声の一覧を控えられない: %w", "cannot keep the voice list: %w", err)
	}
	return list, source.ReplaceFile(filepath.Join(s.voices, voiceList), raw)
}

func (s *Studio) voiceFile(suffix string, parts ...string) string {
	return filepath.Join(s.voices, digest([]byte(strings.Join(parts, "\x00")))+suffix)
}

func speedText(speed float64) string { return strconv.FormatFloat(speed, 'f', -1, 64) }

// WHY: 番号はエンジンや版が違えば別の声を指すので、音声の名にはエンジンの名も入れる
func (s *Studio) samplePath(engine, speaker string, speed float64) string {
	return s.voiceFile(".wav", engine, speaker, speedText(speed))
}

// WHY: 画面の読みは待たせない。無ければ別のプロセスに作らせる
func (s *Studio) Sample(speaker string, speed float64) (Sample, error) {
	path := s.samplePath(s.KeptVoices().Engine, speaker, speed)
	if _, err := os.Stat(path); err == nil {
		return Sample{Path: path}, nil
	}
	if err := s.voiceFolder(); err != nil {
		return Sample{}, err
	}
	if oslock.Held(s.voiceFile(".lock", speaker, speedText(speed))) {
		return Sample{}, nil
	}
	failed := s.voiceFile(".failed", speaker, speedText(speed))
	if info, err := os.Stat(failed); err == nil && s.now() < domain.Instant(info.ModTime().UnixMilli()).Add(failedKept) {
		why, err := os.ReadFile(failed)
		if err != nil {
			return Sample{}, message.Errorf("声を作れなかった理由を読めない: %w", "cannot read why the voice failed: %w", err)
		}
		return Sample{Failed: string(why)}, nil
	}
	args := []string{"video", "sample", speaker, speedText(speed)}
	return Sample{}, s.spawn(args, s.voices, filepath.Join(s.voices, "sample.log"), nil)
}

func (s *Studio) MakeSample(ctx context.Context, speaker string, speed float64) error {
	if err := s.voiceFolder(); err != nil {
		return err
	}
	lock, err := oslock.TryLock(s.voiceFile(".lock", speaker, speedText(speed)))
	if errors.Is(err, oslock.ErrLockHeld) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() {
		_ = lock.Close() // WHY: 閉じられなくても、プロセスが終われば OS がロックを外す
	}()
	failed := s.voiceFile(".failed", speaker, speedText(speed))
	if err := s.speak(ctx, speaker, speed); err != nil {
		return errors.Join(err, os.WriteFile(failed, []byte(err.Error()), 0o600))
	}
	if err := os.Remove(failed); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return message.Errorf("前の理由を消せない: %w", "cannot remove the previous reason: %w", err)
	}
	return nil
}

func (s *Studio) speak(ctx context.Context, speaker string, speed float64) error {
	// WHY: 起こす前に控える。後だと番が使い終わりと見て、作る前に止める
	if err := s.askedEngine(); err != nil {
		return err
	}
	if err := s.engine(ctx); err != nil {
		return err
	}
	list, err := s.Voices(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list.Voices, func(v Voice) bool { return v.Speaker == speaker }) {
		return message.Errorf("声の番号 %s は、エンジンの一覧に無い", "voice %s is not in the engine list", speaker)
	}
	path := s.samplePath(list.Engine, speaker, speed)
	var made struct{}
	if err := s.voiceTool(ctx, &made, "sample", "--speaker", speaker, "--speed", speedText(speed), "--out", path+".part"); err != nil {
		return err
	}
	if err := os.Rename(path+".part", path); err != nil {
		return message.Errorf("声を置けない: %w", "cannot place the voice: %w", err)
	}
	return nil
}
