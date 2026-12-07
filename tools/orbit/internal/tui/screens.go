package tui

type screen int

const (
	screenPlane screen = iota
	screenStacks
	screenCheck
	screenMFA
	screenVerb
	screenApplyConfirm
	screenRun
	screenQuit
)

var screenNames = map[screen]string{
	screenPlane:        "plane",
	screenStacks:       "stacks",
	screenCheck:        "check",
	screenMFA:          "mfa",
	screenVerb:         "verb",
	screenApplyConfirm: "confirm",
	screenRun:          "run",
	screenQuit:         "quit",
}

var planes = []string{"floci", "aws", "dev"}
var verbs = []string{"plan", "apply", "destroy"}
