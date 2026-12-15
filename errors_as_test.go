package iregex_test

import (
	"errors"

	iregex "ltr8.io/iregex"
)

func asSyntax(err error, target **iregex.SyntaxError) bool { return errors.As(err, target) }

func asConstraint(err error, target **iregex.ConstraintError) bool { return errors.As(err, target) }
