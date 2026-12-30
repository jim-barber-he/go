package cmd_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/jim-barber-he/go/aws"
	"github.com/jim-barber-he/go/ssm/cmd"
)

const (
	testType  = "SecureString"
	testValue = "value"
)

// currentParam returns the parameter as it is in the SSM parameter store for the ParamUnchanged tests.
func currentParam() aws.SSMParameter {
	return aws.SSMParameter{
		AllowedPattern: "^[a-z]+$",
		DataType:       "text",
		Description:    "A parameter",
		KeyID:          "alias/aws/ssm",
		Policies:       `[{"Type":"Expiration"}]`,
		Tier:           types.ParameterTierStandard,
		Type:           testType,
		Value:          testValue,
	}
}

func TestParamUnchanged(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		requested aws.SSMParameter
		expected  bool
	}{
		{
			name:      "only type and value supplied",
			requested: aws.SSMParameter{Type: testType, Value: testValue},
			expected:  true,
		},
		{
			name:      "all attributes the same",
			requested: currentParam(),
			expected:  true,
		},
		{
			name:      "value changed",
			requested: aws.SSMParameter{Type: testType, Value: "other"},
			expected:  false,
		},
		{
			name:      "type changed",
			requested: aws.SSMParameter{Type: "String", Value: testValue},
			expected:  false,
		},
		{
			name:      "description changed",
			requested: aws.SSMParameter{Description: "Other", Type: testType, Value: testValue},
			expected:  false,
		},
		{
			name: "tier changed",
			requested: aws.SSMParameter{
				Tier: types.ParameterTierAdvanced, Type: testType, Value: testValue,
			},
			expected: false,
		},
		{
			name:      "data type changed",
			requested: aws.SSMParameter{DataType: "aws:ec2:image", Type: testType, Value: testValue},
			expected:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := cmd.ParamUnchanged(currentParam(), tt.requested); got != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, got)
			}
		})
	}
}

func TestParamUnchangedDefaultDataType(t *testing.T) {
	t.Parallel()

	current := currentParam()
	current.DataType = "aws:ec2:image"

	if cmd.ParamUnchanged(current, aws.SSMParameter{Type: testType, Value: testValue}) {
		t.Error("expected a change when the current data type is not text and none was requested")
	}
}
