//declscope:core

package boardhttp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

const (
	urlLimit   = 2048
	bodyLimit  = 64 * 1024
	tokenBytes = 32
	readLimit  = 30 * time.Second

	tokenHeader   = "X-Loop-Board-Token"
	contentPolicy = "default-src 'self'; connect-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
		"font-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
)

// WHY: ほかの番地で待ち受けると、同じネットワークの別の機械からランナーを起こせる
func Listen(port int) (net.Listener, error) {
	return net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

type Access struct {
	Scheme   string
	Hosts    []string
	Embedded bool
	// WHY: アプリの窓は保存した言語が無いと OS の言語を読めず、初めの言語を渡す口がここだけ
	Language message.Language
}

func local(port int) Access {
	at := ":" + strconv.Itoa(port)
	return Access{Scheme: "http", Hosts: []string{"127.0.0.1" + at, "localhost" + at}}
}

type guard struct {
	access Access
	token  string
}

func newGuard(a Access) (guard, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return guard{}, message.Errorf("合言葉を作れない: %w", "Cannot create the token: %w", err)
	}
	a.Hosts = slices.Clone(a.Hosts)
	return guard{access: a, token: hex.EncodeToString(raw)}, nil
}

func (g guard) refuse(r *http.Request) int {
	switch {
	case len(r.RequestURI) > urlLimit:
		return http.StatusRequestURITooLong
	case !slices.Contains(g.access.Hosts, r.Host):
		return http.StatusForbidden
	}
	return 0
}

// WHY: どれか1つでも外すと、人が開いた別のサイトのページからループに指示を書ける
func (g guard) refuseWrite(r *http.Request) int {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	site, token := r.Header.Values("Sec-Fetch-Site"), r.Header.Values(tokenHeader)
	switch {
	case !g.sameOrigin(r),
		len(site) > 0 && !slices.Equal(site, []string{"same-origin"}),
		len(token) != 1 || subtle.ConstantTimeCompare([]byte(token[0]), []byte(g.token)) != 1:
		return http.StatusForbidden
	case err != nil || kind != "application/json":
		return http.StatusUnsupportedMediaType
	case r.ContentLength < 0 && !g.access.Embedded:
		return http.StatusBadRequest
	case r.ContentLength > bodyLimit:
		return http.StatusRequestEntityTooLarge
	}
	return 0
}

// WHY: アプリの窓は POST に Origin を付けない。ほかの宛先で無いのを通すと、守りが1つ減る
func (g guard) sameOrigin(r *http.Request) bool {
	origin := r.Header.Values("Origin")
	if len(origin) == 0 {
		return g.access.Embedded
	}
	return slices.Equal(origin, []string{g.access.Scheme + "://" + r.Host})
}

// WHY: アプリの窓は長さを付けないので、申告でなく読めた長さでも上限を確かめる
func readBody(r *http.Request) ([]byte, int) {
	body, err := io.ReadAll(io.LimitReader(r.Body, bodyLimit+1))
	switch {
	case err != nil:
		return nil, http.StatusBadRequest
	case len(body) > bodyLimit:
		return nil, http.StatusRequestEntityTooLarge
	}
	return body, 0
}

func guardHeaders(h http.Header) {
	h.Set("Content-Security-Policy", contentPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
}
