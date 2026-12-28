package reply

//declscope:shared
func shapeCheck() shape {
	return shape{body: object(
		collected("tree", prose(shortMax)),
		collected("passed", flag()),
		collected("failures", loose(longMax)),
		collected("quarantined", listOf(prose(shortMax))))}
}
