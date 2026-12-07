package errs

import (
	"errors"
	"fmt"
)

var FailedPrecondition = errors.New("failed precondition")
var NotFound = errors.New("not found")
var AlreadyExists = errors.New("already exists")

type Validation struct {
	Fields map[string]string
}

func NewValidation(fields map[string]string) *Validation {
	return &Validation{Fields: fields}
}

func (v *Validation) Error() string {
	return fmt.Sprintf("validation: %+v", v.Fields)
}
