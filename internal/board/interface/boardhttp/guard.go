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
	"regexp"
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

const (
	tailnetNameLimit = 253
	funnelHeader     = "Tailscale-Funnel-Request"
)

// WHY: 区切りを2つ以上にしないと、端末1つを指さない短い名前を受ける
var tailnetForm = regexp.MustCompile(`^((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.){2,}ts\.net)(?::([1-9][0-9]{0,4}))?$`)

// WHY: 文字列のまま持てる型にすると、形を確かめていない名前が守りの許す Host に入る
type TailnetName struct{ host string }

func NewTailnetName(given string) (TailnetName, error) {
	parts := tailnetForm.FindStringSubmatch(given)
	ok := parts != nil && len(parts[1]) <= tailnetNameLimit
	if ok && parts[2] != "" {
		port, err := strconv.ParseUint(parts[2], 10, 16)
		// WHY: ブラウザは 443 を Host に付けないので、:443 を受けると1度も合わない
		ok = err == nil && port != 443
	}
	if !ok {
		return TailnetName{}, message.Errorf("--tailscale-name に使えない名前: %q（.ts.net で終わる完全な名前を指定する。例: mac.example.ts.net）",
			"Invalid name for --tailscale-name: %q (give the full name ending in .ts.net, e.g. mac.example.ts.net)", given)
	}
	return TailnetName{host: given}, nil
}

func (n TailnetName) URL() string { return "https://" + n.host + "/" }

type Access struct {
	Scheme   string
	Hosts    []string
	Names    []TailnetName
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
	a.Hosts, a.Names = slices.Clone(a.Hosts), slices.Clone(a.Names)
	return guard{access: a, token: hex.EncodeToString(raw)}, nil
}

func (g guard) refuse(r *http.Request) int {
	switch {
	case len(r.RequestURI) > urlLimit:
		return http.StatusRequestURITooLong
	}
	if _, ok := g.schemeOf(r.Host); !ok {
		return http.StatusForbidden
	}
	// WHY: Funnel の要求はインターネットの誰からでも届くので、名前を許した起動では読む口も返さない
	if _, funnel := r.Header[funnelHeader]; funnel && len(g.access.Names) > 0 {
		return http.StatusForbidden
	}
	return 0
}

// WHY: Host と Origin の scheme を別々に引くと、手元の名と https のような混ぜた組が通る
func (g guard) schemeOf(host string) (string, bool) {
	if slices.Contains(g.access.Hosts, host) {
		return g.access.Scheme, true
	}
	if slices.Contains(g.access.Names, TailnetName{host: host}) {
		return "https", true
	}
	return "", false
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
	scheme, ok := g.schemeOf(r.Host)
	return ok && slices.Equal(origin, []string{scheme + "://" + r.Host})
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
