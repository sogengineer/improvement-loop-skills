//declscope:core

package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/sogengineer/improvement-loop-skills/apps/desktop/application/notice"
)

const hashKey = "hash"

func (s *shell) alert(alerts []notice.Alert) {
	for _, a := range alerts {
		err := s.notifier.SendNotification(notifications.NotificationOptions{
			ID: a.ID, Title: a.Title, Subtitle: a.Subtitle, Body: a.Body, Data: map[string]any{hashKey: a.Hash},
		})
		if err != nil {
			s.say(err)
		}
	}
}

func (s *shell) askNotifications() {
	if _, err := s.notifier.RequestNotificationAuthorization(); err != nil {
		s.say(err)
	}
}

func (s *shell) pressed(r notifications.NotificationResult) {
	if r.Error != nil {
		s.say(r.Error)
		return
	}
	hash, _ := r.Response.UserInfo[hashKey].(string) // WHY: まとめた通知は行き先が無く、窓を出すだけでよい
	s.open(hash)
}
