package reply

//declscope:shared
func shapePublish() shape {
	return shape{body: object(
		collected("number", number()),
		collected("state", oneOf("draft", "open", "merged", "closed")),
		collected("head", prose(shortMax)),
		collected("main_head", prose(shortMax)),
		collected("tree", prose(shortMax)),
		collected("refused", loose(longMax)))}
}
