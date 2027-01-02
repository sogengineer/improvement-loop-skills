package reply

//declscope:shared
func shapeReview() shape {
	return shape{body: object(
		required("findings", listOfObjects("id",
			required("id", prose(shortMax)),
			required("severity", oneOf("high", "medium", "low")),
			required("location", prose(shortMax)),
			required("evidence", prose(longMax)),
			required("text", prose(longMax)),
			optional("criterion", prose(shortMax)))))}
}
