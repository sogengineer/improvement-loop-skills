//declscope:core

package boardhttp

import (
	"net/http"
	"net/url"
)

const openPath = "/open"

// WHY: file: や javascript: を渡すと、画面の中身しだいで手元の物が開く。組み直した字だけを渡す
func webURL(body []byte) (string, bool) {
	var given struct{ URL string }
	if !decode(body, &given) {
		return "", false
	}
	at, err := url.Parse(given.URL)
	if err != nil || (at.Scheme != "http" && at.Scheme != "https") || at.Hostname() == "" {
		return "", false
	}
	return at.String(), true
}

func (s *Server) openOutside(body []byte) (int, string) {
	target, ok := webURL(body)
	if !ok {
		return http.StatusBadRequest, refused
	}
	if err := s.Open(target); err != nil {
		s.say(err.Error())
		return http.StatusInternalServerError, failed
	}
	return http.StatusOK, recorded
}
