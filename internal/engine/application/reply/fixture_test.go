//declscope:core
//declscope:shared

package reply

func fenced(body string) string {
	return "考えた結果を返す。\n```loop-result\n" + body + "\n```\n"
}
