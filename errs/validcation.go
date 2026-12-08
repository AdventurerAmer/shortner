package errs

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

type Validation struct {
	Fields map[string]string
}

func NewValidation(fields map[string]string) *Validation {
	return &Validation{Fields: fields}
}

func (v *Validation) Error() string {
	return fmt.Sprintf("validation: %+v", v.Fields)
}

func Validate(s any) error {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		return name
	})
	if err := v.Struct(s); err != nil {
		fields := formatValidationErrors(err)
		return NewValidation(fields)
	}
	return nil
}

func formatValidationErrors(err error) map[string]string {
	fields := make(map[string]string)
	for _, err := range err.(validator.ValidationErrors) {
		key := err.Namespace()
		parts := strings.Split(key, ".")
		field := strings.Join(parts[1:], ".")
		fields[field] = formatErrMsg(err)
	}
	return fields
}

func formatErrMsg(err validator.FieldError) string {
	switch err.Tag() {
	case "required":
		return "This field is required"
	case "email":
		return "Must be a valid email address"
	case "min":
		return "Must be at least " + err.Param() + " characters"
	case "max":
		return "Must be at most " + err.Param() + " characters"
	case "oneof":
		return "Must be one of: " + err.Param()
	case "url":
		return "Must be a valid URL"
	case "len":
		return "Must be exactly " + err.Param() + " characters"
	default:
		return err.Error()
	}
}
