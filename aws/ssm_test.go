package aws_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	awsutil "github.com/jim-barber-he/go/aws"
)

const (
	errParamNotFound       string = "parameter not found"
	nonExistentParm        string = "/nonexistent/parameter"
	paramUser              string = "testuser"
	secureParam            string = "/test/secure-param"
	secureParamDescription string = "Secure test parameter"
	secureParamKeyID       string = "alias/aws/ssm"
	secureParamType        string = string(types.ParameterTypeSecureString)
	secureParamValue       string = "secret-value"
	testParam              string = "/test/parameter"
	testParamArn           string = "arn:aws:ssm:ap-southeast-2:123456789012:parameter" + testParam
	testParamDataType      string = "text"
	testParamDescription   string = "Test parameter"
	testParamType          string = string(types.ParameterTypeString)
	testParamValue         string = "test-value"
)

const secureParamPolicy = `{"Version":"2012-10-17",` +
	`"Statement":[{"Effect":"Allow","Principal":"*","Action":"ssm:GetParameter"}]}`

// mockSSMClient is a mock implementation of the SSM client for testing.
type mockSSMClient struct {
	deleteParameterFunc func(
		ctx context.Context, params *ssm.DeleteParameterInput) (*ssm.DeleteParameterOutput, error)

	describeParametersFunc func(
		ctx context.Context, params *ssm.DescribeParametersInput) (*ssm.DescribeParametersOutput, error)

	getParameterFunc func(ctx context.Context, params *ssm.GetParameterInput) (*ssm.GetParameterOutput, error)

	getParametersByPathFunc func(
		ctx context.Context, params *ssm.GetParametersByPathInput) (*ssm.GetParametersByPathOutput, error)

	putParameterFunc func(ctx context.Context, params *ssm.PutParameterInput) (*ssm.PutParameterOutput, error)
}

func (m *mockSSMClient) DeleteParameter(
	ctx context.Context, params *ssm.DeleteParameterInput, _ ...func(*ssm.Options),
) (*ssm.DeleteParameterOutput, error) {
	if m.deleteParameterFunc != nil {
		return m.deleteParameterFunc(ctx, params)
	}

	return &ssm.DeleteParameterOutput{}, nil
}

func (m *mockSSMClient) DescribeParameters(
	ctx context.Context, params *ssm.DescribeParametersInput, _ ...func(*ssm.Options),
) (*ssm.DescribeParametersOutput, error) {
	if m.describeParametersFunc != nil {
		return m.describeParametersFunc(ctx, params)
	}

	return &ssm.DescribeParametersOutput{}, nil
}

func (m *mockSSMClient) GetParameter(
	ctx context.Context, params *ssm.GetParameterInput, _ ...func(*ssm.Options),
) (*ssm.GetParameterOutput, error) {
	if m.getParameterFunc != nil {
		return m.getParameterFunc(ctx, params)
	}

	return &ssm.GetParameterOutput{}, nil
}

func (m *mockSSMClient) GetParametersByPath(
	ctx context.Context, params *ssm.GetParametersByPathInput, _ ...func(*ssm.Options),
) (*ssm.GetParametersByPathOutput, error) {
	if m.getParametersByPathFunc != nil {
		return m.getParametersByPathFunc(ctx, params)
	}

	return &ssm.GetParametersByPathOutput{}, nil
}

func (m *mockSSMClient) PutParameter(
	ctx context.Context, params *ssm.PutParameterInput, _ ...func(*ssm.Options),
) (*ssm.PutParameterOutput, error) {
	if m.putParameterFunc != nil {
		return m.putParameterFunc(ctx, params)
	}

	return &ssm.PutParameterOutput{}, nil
}

func TestSSMClient(t *testing.T) {
	t.Parallel()

	cfg := aws.Config{}
	client := awsutil.SSMClient(cfg)

	if client == nil {
		t.Fatal("SSMClient() returned nil")
	}
}

func TestSSMDelete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		parameterName string
		mockFunc      func(
			ctx context.Context, params *ssm.DeleteParameterInput,
		) (*ssm.DeleteParameterOutput, error)
		expectedError bool
		errorContains string
	}{
		{
			name:          "successful deletion",
			parameterName: testParam,
			mockFunc: func(
				_ context.Context, _ *ssm.DeleteParameterInput,
			) (*ssm.DeleteParameterOutput, error) {
				return &ssm.DeleteParameterOutput{}, nil
			},
			expectedError: false,
		},
		{
			name:          errParamNotFound,
			parameterName: nonExistentParm,
			mockFunc: func(
				_ context.Context, _ *ssm.DeleteParameterInput,
			) (*ssm.DeleteParameterOutput, error) {
				return nil, &types.ParameterNotFound{Message: aws.String(errParamNotFound)}
			},
			expectedError: true,
			errorContains: "failed to delete parameter",
		},
		{
			name:          "access denied",
			parameterName: "/restricted/parameter",
			mockFunc: func(
				_ context.Context, _ *ssm.DeleteParameterInput,
			) (*ssm.DeleteParameterOutput, error) {
				return nil, errAccessDenied
			},
			expectedError: true,
			errorContains: "failed to delete parameter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockClient := &mockSSMClient{
				deleteParameterFunc: tt.mockFunc,
			}

			ctx := context.Background()
			err := awsutil.SSMDelete(ctx, mockClient, tt.parameterName)

			if tt.expectedError {
				if err == nil {
					t.Fatal("expected error but got nil")
				}

				if tt.errorContains != "" && !errorContains(err.Error(), tt.errorContains) {
					t.Fatalf("expected error to contain %q, got %q", tt.errorContains, err.Error())
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestSSMDescribeParameter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		parameterName string
		mockFunc      func(
			ctx context.Context, params *ssm.DescribeParametersInput) (*ssm.DescribeParametersOutput, error)
		expectedAllowedPattern string
		expectedDescription    string
		expectedKeyID          string
		expectedLastModUser    string
		expectedPolicies       string
		expectedTier           types.ParameterTier
		expectedError          bool
		errorContains          string
	}{
		{
			name:          "successful describe string parameter",
			parameterName: "/test/string-param",
			mockFunc: func(
				_ context.Context, _ *ssm.DescribeParametersInput,
			) (*ssm.DescribeParametersOutput, error) {
				return &ssm.DescribeParametersOutput{
					Parameters: []types.ParameterMetadata{
						{
							AllowedPattern:   aws.String("^[a-zA-Z0-9]+$"),
							Description:      aws.String(testParamDescription),
							LastModifiedUser: aws.String(paramUser),
							Type:             types.ParameterTypeString,
							Tier:             types.ParameterTierStandard,
						},
					},
				}, nil
			},
			expectedAllowedPattern: "^[a-zA-Z0-9]+$",
			expectedDescription:    testParamDescription,
			expectedKeyID:          "",
			expectedLastModUser:    paramUser,
			expectedPolicies:       "",
			expectedTier:           types.ParameterTierStandard,
			expectedError:          false,
		},
		{
			name:          "successful describe secure string parameter",
			parameterName: secureParam,
			mockFunc: func(
				_ context.Context, _ *ssm.DescribeParametersInput,
			) (*ssm.DescribeParametersOutput, error) {
				return &ssm.DescribeParametersOutput{
					Parameters: []types.ParameterMetadata{
						{
							Description:      aws.String(secureParamDescription),
							KeyId:            aws.String(secureParamKeyID),
							LastModifiedUser: aws.String(paramUser),
							Type:             types.ParameterTypeSecureString,
							Tier:             types.ParameterTierStandard,
							Policies: []types.ParameterInlinePolicy{
								{
									PolicyText: aws.String(secureParamPolicy),
								},
							},
						},
					},
				}, nil
			},
			expectedAllowedPattern: "",
			expectedDescription:    secureParamDescription,
			expectedKeyID:          secureParamKeyID,
			expectedLastModUser:    paramUser,
			expectedPolicies:       "[" + secureParamPolicy + "]",
			expectedTier:           types.ParameterTierStandard,
			expectedError:          false,
		},
		{
			name:          errParamNotFound,
			parameterName: nonExistentParm,
			mockFunc: func(
				_ context.Context, _ *ssm.DescribeParametersInput,
			) (*ssm.DescribeParametersOutput, error) {
				return &ssm.DescribeParametersOutput{
					Parameters: []types.ParameterMetadata{},
				}, nil
			},
			expectedError: true,
			errorContains: "expected 1 parameter, got 0",
		},
		{
			name:          "multiple parameters returned",
			parameterName: testParam,
			mockFunc: func(
				_ context.Context, _ *ssm.DescribeParametersInput,
			) (*ssm.DescribeParametersOutput, error) {
				return &ssm.DescribeParametersOutput{
					Parameters: []types.ParameterMetadata{
						{Name: aws.String("/test/parameter1")},
						{Name: aws.String("/test/parameter2")},
					},
				}, nil
			},
			expectedError: true,
			errorContains: "expected 1 parameter, got 2",
		},
		{
			name:          "API error",
			parameterName: testParam,
			mockFunc: func(
				_ context.Context, _ *ssm.DescribeParametersInput,
			) (*ssm.DescribeParametersOutput, error) {
				return nil, errAPIError
			},
			expectedError: true,
			errorContains: "failed to describe parameter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockClient := &mockSSMClient{
				describeParametersFunc: tt.mockFunc,
			}

			ctx := context.Background()

			var param awsutil.SSMParameter

			err := awsutil.SSMDescribeParameter(ctx, mockClient, tt.parameterName, &param)

			if tt.expectedError {
				if err == nil {
					t.Fatal("expected error but got nil")
				}

				if tt.errorContains != "" && !errorContains(err.Error(), tt.errorContains) {
					t.Fatalf("expected error to contain %q, got %q", tt.errorContains, err.Error())
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if param.AllowedPattern != tt.expectedAllowedPattern {
				t.Errorf("expected allowedPattern %q, got %q",
					tt.expectedAllowedPattern, param.AllowedPattern)
			}

			if param.Description != tt.expectedDescription {
				t.Errorf("expected description %q, got %q", tt.expectedDescription, param.Description)
			}

			if param.KeyID != tt.expectedKeyID {
				t.Errorf("expected keyID %q, got %q", tt.expectedKeyID, param.KeyID)
			}

			if param.LastModifiedUser != tt.expectedLastModUser {
				t.Errorf("expected lastModifiedUser %q, got %q",
					tt.expectedLastModUser, param.LastModifiedUser)
			}

			if param.Policies != tt.expectedPolicies {
				t.Errorf("expected policies %q, got %q", tt.expectedPolicies, param.Policies)
			}

			if param.Tier != tt.expectedTier {
				t.Errorf("expected tier %v, got %v", tt.expectedTier, param.Tier)
			}
		})
	}
}

// putRequiresDataTypeAndPolicies is a mock PutParameter that fails unless the DataType and Policies fields are set.
func putRequiresDataTypeAndPolicies(
	_ context.Context, params *ssm.PutParameterInput,
) (*ssm.PutParameterOutput, error) {
	if aws.ToString(params.DataType) != "aws:ec2:image" ||
		!strings.Contains(aws.ToString(params.Policies), "Expiration") {
		return nil, errDataTypeOrPoliciesNotSet
	}

	return &ssm.PutParameterOutput{Version: int64(1)}, nil
}

// errorContains checks if an error message contains a substring.
func errorContains(errMsg, substr string) bool {
	return strings.Contains(errMsg, substr)
}

func TestSSMGet(t *testing.T) {
	t.Parallel()

	testTime := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name             string
		parameterName    string
		describe         bool
		getParameterFunc func(
			ctx context.Context, params *ssm.GetParameterInput,
		) (*ssm.GetParameterOutput, error)
		describeParamsFunc func(
			ctx context.Context, params *ssm.DescribeParametersInput,
		) (*ssm.DescribeParametersOutput, error)
		expectedParam awsutil.SSMParameter
		expectedError bool
		errorContains string
	}{
		{
			name:          "successful get without describe",
			parameterName: testParam,
			describe:      false,
			getParameterFunc: func(
				_ context.Context, _ *ssm.GetParameterInput,
			) (*ssm.GetParameterOutput, error) {
				return &ssm.GetParameterOutput{
					Parameter: &types.Parameter{
						ARN:              aws.String(testParamArn),
						DataType:         aws.String(testParamDataType),
						LastModifiedDate: aws.Time(testTime),
						Name:             aws.String(testParam),
						Type:             types.ParameterTypeString,
						Value:            aws.String(testParamValue),
						Version:          int64(1),
					},
				}, nil
			},
			expectedParam: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType,
				LastModifiedDate: testTime,
				Name:             testParam,
				Type:             testParamType,
				Value:            testParamValue,
				Version:          1,
			},
			expectedError: false,
		},
		{
			name:          "successful get with describe",
			parameterName: testParam,
			describe:      true,
			getParameterFunc: func(
				_ context.Context, _ *ssm.GetParameterInput,
			) (*ssm.GetParameterOutput, error) {
				return &ssm.GetParameterOutput{
					Parameter: &types.Parameter{
						ARN:              aws.String(testParamArn),
						DataType:         aws.String(testParamDataType),
						LastModifiedDate: aws.Time(testTime),
						Name:             aws.String("/test/parameter"),
						Type:             types.ParameterTypeString,
						Value:            aws.String(testParamValue),
						Version:          int64(1),
					},
				}, nil
			},
			describeParamsFunc: func(
				_ context.Context, _ *ssm.DescribeParametersInput,
			) (*ssm.DescribeParametersOutput, error) {
				return &ssm.DescribeParametersOutput{
					Parameters: []types.ParameterMetadata{
						{
							Description:      aws.String(testParamDescription),
							LastModifiedUser: aws.String(paramUser),
							Type:             types.ParameterTypeString,
							Tier:             types.ParameterTierStandard,
						},
					},
				}, nil
			},
			expectedParam: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType,
				Description:      testParamDescription,
				LastModifiedDate: testTime,
				LastModifiedUser: paramUser,
				Name:             testParam,
				Tier:             types.ParameterTierStandard,
				Type:             testParamType,
				Value:            testParamValue,
				Version:          1,
			},
			expectedError: false,
		},
		{
			name:          "parameter with nil data type",
			parameterName: testParam,
			describe:      false,
			getParameterFunc: func(
				_ context.Context, _ *ssm.GetParameterInput,
			) (*ssm.GetParameterOutput, error) {
				return &ssm.GetParameterOutput{
					Parameter: &types.Parameter{
						ARN:              aws.String(testParamArn),
						DataType:         nil, // nil data type.
						LastModifiedDate: aws.Time(testTime),
						Name:             aws.String("/test/parameter"),
						Type:             types.ParameterTypeString,
						Value:            aws.String(testParamValue),
						Version:          int64(1),
					},
				}, nil
			},
			expectedParam: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType, // should default to "text".
				LastModifiedDate: testTime,
				Name:             testParam,
				Type:             testParamType,
				Value:            testParamValue,
				Version:          1,
			},
			expectedError: false,
		},
		{
			name:          "decryption error then fallback",
			parameterName: secureParam,
			describe:      false,
			getParameterFunc: func(
				_ context.Context, params *ssm.GetParameterInput,
			) (*ssm.GetParameterOutput, error) {
				// First call with decryption fails, second call without decryption succeeds.
				if aws.ToBool(params.WithDecryption) {
					return nil, errDecryptionFailed
				}

				return &ssm.GetParameterOutput{
					Parameter: &types.Parameter{
						ARN:              aws.String(testParamArn),
						DataType:         aws.String(testParamDataType),
						LastModifiedDate: aws.Time(testTime),
						Name:             aws.String(secureParam),
						Type:             types.ParameterTypeSecureString,
						Value:            aws.String(""), // Cleared on decryption failure.
						Version:          int64(1),
					},
				}, nil
			},
			expectedParam: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType,
				Error:            "decryption failed",
				LastModifiedDate: testTime,
				Name:             secureParam,
				Type:             secureParamType,
				Value:            "",
				Version:          1,
			},
			expectedError: false,
		},
		{
			name:          errParamNotFound,
			parameterName: nonExistentParm,
			describe:      false,
			getParameterFunc: func(
				_ context.Context, _ *ssm.GetParameterInput,
			) (*ssm.GetParameterOutput, error) {
				return nil, &types.ParameterNotFound{Message: aws.String(errParamNotFound)}
			},
			expectedError: true,
			errorContains: "failed to get parameter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockClient := &mockSSMClient{
				getParameterFunc:       tt.getParameterFunc,
				describeParametersFunc: tt.describeParamsFunc,
			}

			ctx := context.Background()
			param, err := awsutil.SSMGet(ctx, mockClient, tt.parameterName, tt.describe)

			if tt.expectedError {
				if err == nil {
					t.Fatal("expected error but got nil")
				}

				if tt.errorContains != "" && !errorContains(err.Error(), tt.errorContains) {
					t.Fatalf("expected error to contain %q, got %q", tt.errorContains, err.Error())
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Compare individual fields.
			if param.ARN != tt.expectedParam.ARN {
				t.Errorf("expected ARN %q, got %q", tt.expectedParam.ARN, param.ARN)
			}

			if param.DataType != tt.expectedParam.DataType {
				t.Errorf("expected DataType %q, got %q", tt.expectedParam.DataType, param.DataType)
			}

			if param.Description != tt.expectedParam.Description {
				t.Errorf("expected Description %q, got %q",
					tt.expectedParam.Description, param.Description)
			}

			if param.Error != tt.expectedParam.Error {
				t.Errorf("expected Error %q, got %q", tt.expectedParam.Error, param.Error)
			}

			if !param.LastModifiedDate.Equal(tt.expectedParam.LastModifiedDate) {
				t.Errorf("expected LastModifiedDate %v, got %v",
					tt.expectedParam.LastModifiedDate, param.LastModifiedDate)
			}

			if param.LastModifiedUser != tt.expectedParam.LastModifiedUser {
				t.Errorf("expected LastModifiedUser %q, got %q",
					tt.expectedParam.LastModifiedUser, param.LastModifiedUser)
			}

			if param.Name != tt.expectedParam.Name {
				t.Errorf("expected Name %q, got %q", tt.expectedParam.Name, param.Name)
			}

			if param.Tier != tt.expectedParam.Tier {
				t.Errorf("expected Tier %v, got %v", tt.expectedParam.Tier, param.Tier)
			}

			if param.Type != tt.expectedParam.Type {
				t.Errorf("expected Type %q, got %q", tt.expectedParam.Type, param.Type)
			}

			if param.Value != tt.expectedParam.Value {
				t.Errorf("expected Value %q, got %q", tt.expectedParam.Value, param.Value)
			}

			if param.Version != tt.expectedParam.Version {
				t.Errorf("expected Version %d, got %d", tt.expectedParam.Version, param.Version)
			}
		})
	}
}

func TestSSMPut(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		parameter *awsutil.SSMParameter
		mockFunc  func(
			ctx context.Context, params *ssm.PutParameterInput,
		) (*ssm.PutParameterOutput, error)
		expectedVersion int64
		expectedError   bool
		errorContains   string
	}{
		{
			name: "successful put string parameter",
			parameter: &awsutil.SSMParameter{
				Name:        testParam,
				Value:       testParamValue,
				Type:        testParamType,
				Description: testParamDescription,
				Tier:        types.ParameterTierStandard,
			},
			mockFunc: func(_ context.Context, _ *ssm.PutParameterInput) (*ssm.PutParameterOutput, error) {
				return &ssm.PutParameterOutput{Version: int64(2)}, nil
			},
			expectedVersion: 2,
			expectedError:   false,
		},
		{
			name: "successful put secure string parameter",
			parameter: &awsutil.SSMParameter{
				Name:        secureParam,
				Value:       secureParamValue,
				Type:        secureParamType,
				KeyID:       secureParamKeyID,
				Description: secureParamDescription,
			},
			mockFunc: func(
				_ context.Context, params *ssm.PutParameterInput,
			) (*ssm.PutParameterOutput, error) {
				// Verify that KeyId is set for SecureString.
				if aws.ToString(params.KeyId) != secureParamKeyID {
					return nil, errKeyIDNotSet
				}

				return &ssm.PutParameterOutput{Version: int64(1)}, nil
			},
			expectedVersion: 1,
			expectedError:   false,
		},
		{
			name: "successful put with allowed pattern",
			parameter: &awsutil.SSMParameter{
				Name:           "/test/pattern-parameter",
				Value:          "ABC123",
				Type:           testParamType,
				AllowedPattern: "^[A-Z0-9]+$",
			},
			mockFunc: func(_ context.Context, _ *ssm.PutParameterInput) (*ssm.PutParameterOutput, error) {
				return &ssm.PutParameterOutput{Version: int64(1)}, nil
			},
			expectedVersion: 1,
			expectedError:   false,
		},
		{
			name: "successful put with data type and policies",
			parameter: &awsutil.SSMParameter{
				DataType: "aws:ec2:image",
				Name:     "/test/policy-parameter",
				Policies: `[{"Type":"Expiration","Version":"1.0",` +
					`"Attributes":{"Timestamp":"2027-01-01T00:00:00Z"}}]`,
				Tier:  types.ParameterTierAdvanced,
				Type:  testParamType,
				Value: "ami-12345678",
			},
			mockFunc:        putRequiresDataTypeAndPolicies,
			expectedVersion: 1,
			expectedError:   false,
		},
		{
			name: "parameter validation error",
			parameter: &awsutil.SSMParameter{
				Name:  "/invalid/parameter",
				Value: "invalid-value",
				Type:  testParamType,
			},
			mockFunc: func(_ context.Context, _ *ssm.PutParameterInput) (*ssm.PutParameterOutput, error) {
				return nil, errValidationError
			},
			expectedError: true,
			errorContains: "failed to put parameter",
		},
		{
			name: "access denied error",
			parameter: &awsutil.SSMParameter{
				Name:  "/restricted/parameter",
				Value: testParamValue,
				Type:  testParamType,
			},
			mockFunc: func(_ context.Context, _ *ssm.PutParameterInput) (*ssm.PutParameterOutput, error) {
				return nil, errAccessDenied
			},
			expectedError: true,
			errorContains: "failed to put parameter",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockClient := &mockSSMClient{
				putParameterFunc: tt.mockFunc,
			}

			ctx := context.Background()
			version, err := awsutil.SSMPut(ctx, mockClient, tt.parameter)

			if tt.expectedError {
				if err == nil {
					t.Fatal("expected error but got nil")
				}

				if tt.errorContains != "" && !errorContains(err.Error(), tt.errorContains) {
					t.Fatalf("expected error to contain %q, got %q", tt.errorContains, err.Error())
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if version != tt.expectedVersion {
				t.Errorf("expected version %d, got %d", tt.expectedVersion, version)
			}
		})
	}
}

func TestSSMParameterPrint(t *testing.T) {
	t.Parallel()

	testTime := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)

	const (
		textStart = "ARN: " + testParamArn + "\nDataType: text\nDescription: Test parameter\n" +
			"LastModifiedDate: 2023-01-01 12:00:00 +0000 UTC\nName: /test/parameter\nType: String\n"
		jsonStart = `{"arn":"` + testParamArn + `","dataType":"text","description":"Test parameter",` +
			`"lastModifiedDate":"2023-01-01T12:00:00Z","name":"/test/parameter","type":"String",`
	)

	tests := []struct {
		name      string
		param     awsutil.SSMParameter
		hideValue bool
		json      bool
		expected  string
	}{
		{
			name: "print text format with value",
			param: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType,
				Description:      testParamDescription,
				LastModifiedDate: testTime,
				Name:             testParam,
				Type:             testParamType,
				Value:            testParamValue,
				Version:          1,
			},
			hideValue: false,
			json:      false,
			expected:  textStart + "Value: test-value\nVersion: 1\n",
		},
		{
			name: "print text format without value",
			param: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType,
				Description:      testParamDescription,
				LastModifiedDate: testTime,
				Name:             testParam,
				Type:             testParamType,
				Value:            testParamValue,
				Version:          1,
			},
			hideValue: true,
			json:      false,
			expected:  textStart + "Version: 1\n",
		},
		{
			name: "print JSON format with value",
			param: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType,
				Description:      testParamDescription,
				LastModifiedDate: testTime,
				Name:             testParam,
				Type:             testParamType,
				Value:            testParamValue,
				Version:          1,
			},
			hideValue: false,
			json:      true,
			expected:  jsonStart + `"value":"test-value","version":1}` + "\n",
		},
		{
			name: "print JSON format without value",
			param: awsutil.SSMParameter{
				ARN:              testParamArn,
				DataType:         testParamDataType,
				Description:      testParamDescription,
				LastModifiedDate: testTime,
				Name:             testParam,
				Type:             testParamType,
				Value:            testParamValue,
				Version:          1,
			},
			hideValue: true,
			json:      true,
			expected:  jsonStart + `"version":1}` + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			tt.param.Print(&out, tt.hideValue, tt.json)

			if out.String() != tt.expected {
				t.Errorf("Print() = %q, expected %q", out.String(), tt.expected)
			}
		})
	}
}
