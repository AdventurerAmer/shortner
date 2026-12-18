package errs

import (
	"errors"
)

var FailedPrecondition = errors.New("failed precondition")
var NotFound = errors.New("not found")
var AlreadyExists = errors.New("already exists")
var Unauthenticated = errors.New("unauthenticated")
var Unverified = errors.New("unverified")
