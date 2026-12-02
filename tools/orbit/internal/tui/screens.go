package tui

type screen int

const (
	screenPlane screen = iota
	screenStacks
	screenCheck
	screenMFA
	screenVerb
	screenRun
	screenSummary
)

var screenNames = map[screen]string{
	screenPlane:   "plane",
	screenStacks:  "stacks",
	screenCheck:   "check",
	screenMFA:     "mfa",
	screenVerb:    "verb",
	screenRun:     "run",
	screenSummary: "summary",
}

var planes = []string{"floci", "aws", "dev"}
var verbs = []string{"plan", "apply", "destroy"}
