//declscope:core

package wrap

import "fmt"

type UsageLimitError struct{ WakeAt string }

func (e *UsageLimitError) Error() string {
	return fmt.Sprintf("使用量の上限に当たった（明け: %q）", e.WakeAt)
}

type ProviderDownError struct{ WakeAt string }

func (e *ProviderDownError) Error() string {
	return fmt.Sprintf("提供元につながらない（明け: %q）", e.WakeAt)
}

type DeniedError struct{ Operations []string }

func (e *DeniedError) Error() string {
	return fmt.Sprintf("権限に断られた操作が %d 件ある", len(e.Operations))
}

// WHY: 出し口が前提の不成立で断った（スクリプトの終了コード3）。Text は断りの文で、PR の結果の断りの欄に入る
type RefusedError struct{ Text string }

func (e *RefusedError) Error() string {
	return "出し口に断られた: " + e.Text
}
