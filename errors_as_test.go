package iregex_test

import (
	"errors"

	iregex "github.com/ltr8-io/ltr8-iregex-go"
)

func asSyntax(err error, target **iregex.SyntaxError) bool { return errors.As(err, target) }

func asConstraint(err error, target **iregex.ConstraintError) bool { return errors.As(err, target) }
