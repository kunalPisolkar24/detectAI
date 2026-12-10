package tui

type screen int

const (
	screenPlane screen = iota
	screenStacks
	screenCheck
	screenMFA
	screenVerb
	screenApplyConfirm
	screenState
	screenStateConfirm
	screenDestroyOptions
	screenRun
	screenQuit
)

var screenNames = map[screen]string{
	screenPlane:          "plane",
	screenStacks:         "stacks",
	screenCheck:          "check",
	screenMFA:            "mfa",
	screenVerb:           "verb",
	screenApplyConfirm:   "confirm",
	screenState:          "state",
	screenStateConfirm:   "confirm",
	screenDestroyOptions: "destroy-options",
	screenRun:            "run",
	screenQuit:           "quit",
}

var defaultPlanes = []string{"floci", "aws", "dev"}
var verbs = []string{"plan", "apply", "destroy"}
