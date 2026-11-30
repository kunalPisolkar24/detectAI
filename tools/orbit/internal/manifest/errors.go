package manifest

import "strings"

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

type Errors []ValidationError

func (errs *Errors) Error() string {
	var b strings.Builder
	for i, err := range *errs {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("error: ")
		b.WriteString(err.Error())
	}
	return b.String()
}
