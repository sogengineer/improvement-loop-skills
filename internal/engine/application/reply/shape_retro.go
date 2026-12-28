package reply

//declscope:shared
func shapeRetro() shape {
	return shape{body: object(
		collected("metrics", prose(shortMax)),
		required("review", prose(shortMax)),
		optional("requests", listOf(object(
			required("title", prose(shortMax)),
			required("text", prose(longMax))))))}
}
