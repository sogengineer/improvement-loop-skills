//declscope:core

package locale

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/platform/infrastructure/bounded"
)

const answerLimit = 2 * time.Second

func Detect() message.Language {
	if all := os.Getenv("LC_ALL"); all != "" {
		return first(all)
	}
	// WHY: Mac の端末の LANG は、OS を日本語にしていても英語のことが多い
	if tags := preferred(); len(tags) > 0 {
		return first(tags...)
	}
	if messages := os.Getenv("LC_MESSAGES"); messages != "" {
		return first(messages)
	}
	return first(os.Getenv("LANG"))
}

func first(tags ...string) message.Language {
	for _, tag := range tags {
		if l, ok := message.NewLanguage(tag); ok {
			return l
		}
	}
	return message.English
}

func preferred() []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), answerLimit)
	defer cancel()
	out, err := bounded.Command(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return nil
	}
	return listed(string(out))
}

func listed(out string) []string {
	return strings.FieldsFunc(out, func(r rune) bool { return strings.ContainsRune("()\", \n", r) })
}
