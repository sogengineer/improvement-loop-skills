//go:build !unix

//declscope:namespace process

// WHY: 配る実行ファイルは darwin と linux だけ（internal/platform）。ほかの OS でも lint で組み立てられるよう、起こせないと返す
package process

import (
	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
	"github.com/sogengineer/improvement-loop-skills/internal/record/domain"
	"github.com/sogengineer/improvement-loop-skills/internal/runner/application"
)

var errProcessUnsupported = message.Errorf("この OS ではエージェントを起こせない", "Agents cannot be launched on this OS")

type processUnsupported struct{}

func NewProcesses(string, string, []string, application.Clock, message.Language) application.ProcessPort {
	return processUnsupported{}
}

func (processUnsupported) StartHeld(application.LaunchSpec) (application.Child, error) {
	return nil, errProcessUnsupported
}

func (processUnsupported) StopGroup(domain.Group) (bool, error) {
	return false, errProcessUnsupported
}
