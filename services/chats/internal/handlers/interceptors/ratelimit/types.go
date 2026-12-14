package ratelimit

type scope string

type Limits struct {
	Read   int
	Create int
	Write  int
}
