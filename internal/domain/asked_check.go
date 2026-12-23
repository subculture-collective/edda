package domain

const (
	// RequestCheckTool is the storyteller's tool that asks the player for one
	// ability check or saving throw.
	RequestCheckTool = "request_check"

	// AskedCheckTool is the history record a story turn leaves when it takes up
	// a requested check. It closes the request, rolled or not.
	AskedCheckTool = "asked_check"
)
