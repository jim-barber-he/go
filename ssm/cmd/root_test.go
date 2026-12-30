package cmd_test

import (
	"errors"
	"io"
	"testing"

	"github.com/jim-barber-he/go/ssm/cmd"
)

//nolint:paralleltest // NewRootCmd calls cobra.AddTemplateFunc, which writes to a global map in cobra.
func TestCommandValidation(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected error
	}{
		{
			name:     "get with brief and full",
			args:     []string{"get", "--brief", "--full", "dev", "x"},
			expected: cmd.ErrInvalidParamCombo,
		},
		{
			name:     "list with env and json",
			args:     []string{"list", "--env", "--json", "dev"},
			expected: cmd.ErrInvalidParamCombo,
		},
		{
			name:     "list with full and verbose",
			args:     []string{"list", "--full", "--verbose", "dev"},
			expected: cmd.ErrInvalidParamCombo,
		},
		{
			name:     "put with invalid tier",
			args:     []string{"put", "--tier", "Bogus", "dev", "x", "y"},
			expected: cmd.ErrInvalidTier,
		},
		{
			name:     "put with invalid data type",
			args:     []string{"put", "--data-type", "bogus", "dev", "x", "y"},
			expected: cmd.ErrInvalidDataType,
		},
		{name: "invalid environment", args: []string{"delete", "BAD_ENV", "x"}, expected: cmd.ErrInvalidEnv},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootCmd := cmd.NewRootCmd()
			rootCmd.SetArgs(tt.args)
			rootCmd.SetOut(io.Discard)
			rootCmd.SetErr(io.Discard)

			err := rootCmd.ExecuteContext(t.Context())
			if !errors.Is(err, tt.expected) {
				t.Errorf("expected error %v, got %v", tt.expected, err)
			}
		})
	}
}
