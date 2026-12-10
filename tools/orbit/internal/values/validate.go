package values

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var regionRE = regexp.MustCompile(`^[a-z]{2}-[a-z]+-[0-9]+$`)

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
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

func ValidateValues(values Values, rules []manifest.Rule) Errors {
	var errs Errors
	add := func(field, format string, args ...any) {
		errs = append(errs, ValidationError{Field: field, Message: fmt.Sprintf(format, args...)})
	}

	for _, rule := range rules {
		switch rule.Kind {
		case "min_length":
			key, ok := rule.Params["key"].(string)
			floor, hasFloor := number(rule.Params["value"])
			if !ok || !hasFloor {
				add(rule.Kind, "needs a key and a value")
				continue
			}
			if utf8.RuneCountInString(values[key]) < int(floor) {
				add(key, "missing or shorter than %d chars", int(floor))
			}
		case "required_with":
			trigger, hasTrigger := rule.Params["trigger"].(string)
			key, hasKey := rule.Params["key"].(string)
			floor, hasFloor := number(rule.Params["min_length"])
			if !hasTrigger || !hasKey || !hasFloor {
				add(rule.Kind, "needs a trigger, a key and a min_length")
				continue
			}
			if values[trigger] != "" && utf8.RuneCountInString(values[key]) < int(floor) {
				add(key, "missing or shorter than %d chars while %s is set", int(floor), trigger)
			}
		case "url":
			key, ok := rule.Params["key"].(string)
			schemes, hasSchemes := rule.Params["schemes"].([]any)
			if !ok || !hasSchemes || len(schemes) == 0 {
				add(rule.Kind, "needs a key and a non-empty schemes list")
				continue
			}
			raw := values[key]
			if raw == "" {
				continue
			}
			parsed, err := url.Parse(raw)
			if err != nil || parsed.Host == "" {
				add(key, "is not a URL with a host")
				continue
			}
			allowed := false
			for _, scheme := range schemes {
				if text, ok := scheme.(string); ok && text == parsed.Scheme {
					allowed = true
				}
			}
			if !allowed {
				add(key, "must use one of %v", schemes)
			}
		default:
			add(rule.Kind, "unknown rule kind %q", rule.Kind)
		}
	}

	if region := values["AWS_REGION"]; region != "" && !regionRE.MatchString(region) {
		add("AWS_REGION", "%q is not a region code", region)
	}
	if posture := values["ENV_TYPE"]; posture != "" && posture != "dev" && posture != "prod" {
		add("ENV_TYPE", "%q must be dev or prod", posture)
	}
	if window := values["SECRET_RECOVERY_WINDOW"]; window != "" {
		days, err := strconv.Atoi(window)
		if err != nil || (days != 0 && (days < 7 || days > 30)) {
			add("SECRET_RECOVERY_WINDOW", "must be 0 or between 7 and 30")
		}
	}

	return errs
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}
