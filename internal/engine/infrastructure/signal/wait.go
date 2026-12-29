//declscope:core

// WHY: 合図を待たずに用意に入ると、ランナーが組の番号を記録し終える前に動き出す
package signal

import "github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"

var ErrNoSignal = message.Errorf("合図の前にランナーが居なくなった。始めずに終わる", "The runner disappeared before the signal. Exiting without starting")
