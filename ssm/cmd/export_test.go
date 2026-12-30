package cmd

import (
	"github.com/jim-barber-he/go/aws"
	"github.com/spf13/cobra"
)

// Errors exposed to the cmd_test package.
var (
	ErrInvalidDataType   = errInvalidDataType
	ErrInvalidEnv        = errInvalidEnv
	ErrInvalidParamCombo = errInvalidParamCombo
	ErrInvalidTier       = errInvalidTier
)

// NewRootCmd exposes newRootCmd to the cmd_test package.
func NewRootCmd() *cobra.Command {
	return newRootCmd()
}

// ParamUnchanged exposes paramUnchanged to the cmd_test package.
func ParamUnchanged(current, requested aws.SSMParameter) bool {
	return paramUnchanged(current, requested)
}
