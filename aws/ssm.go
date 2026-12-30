package aws

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/jim-barber-he/go/util"
	"golang.org/x/sync/errgroup"
)

// Number of concurrent SSM API calls to allow.
const ssmConcurrencyLimit = 20

// SSMClientInterface is the subset of the SSM client used by the SSM* functions.
type SSMClientInterface interface {
	DeleteParameter(
		ctx context.Context, params *ssm.DeleteParameterInput, optFns ...func(*ssm.Options),
	) (*ssm.DeleteParameterOutput, error)
	DescribeParameters(
		ctx context.Context, params *ssm.DescribeParametersInput, optFns ...func(*ssm.Options),
	) (*ssm.DescribeParametersOutput, error)
	GetParameter(
		ctx context.Context, params *ssm.GetParameterInput, optFns ...func(*ssm.Options),
	) (*ssm.GetParameterOutput, error)
	GetParametersByPath(
		ctx context.Context, params *ssm.GetParametersByPathInput, optFns ...func(*ssm.Options),
	) (*ssm.GetParametersByPathOutput, error)
	PutParameter(
		ctx context.Context, params *ssm.PutParameterInput, optFns ...func(*ssm.Options),
	) (*ssm.PutParameterOutput, error)
}

// SSMParameter represents some of the fields that makes up a parameter in the AWS SSM Parameter Store.
type SSMParameter struct {
	AllowedPattern   string              `json:"allowedPattern,omitempty"`
	ARN              string              `json:"arn"`
	DataType         string              `json:"dataType"`
	Description      string              `json:"description,omitempty"`
	Error            string              `json:"error,omitempty"`
	KeyID            string              `json:"keyId,omitempty"`
	LastModifiedDate time.Time           `json:"lastModifiedDate"`
	LastModifiedUser string              `json:"lastModifiedUser,omitempty"`
	Name             string              `json:"name"`
	Policies         string              `json:"policies,omitempty"`
	Tier             types.ParameterTier `json:"tier,omitempty"`
	Type             string              `json:"type"`
	Value            string              `json:"value"`
	Version          int64               `json:"version"`
}

// Print writes the SSMParameter to out, optionally excluding the value.
// The json parameter controls if the output is in JSON format or not.
func (p *SSMParameter) Print(out io.Writer, hideValue, json bool) {
	if json {
		printJSON(out, *p, hideValue)
	} else {
		printText(out, *p, hideValue)
	}
}

// printJSON is a helper function to print an SSMParameter in JSON format.
func printJSON(out io.Writer, param SSMParameter, hideValue bool) {
	var (
		err      error
		jsonData []byte
	)

	if hideValue {
		jsonData, err = util.MarshalWithoutFields(param, "value")
	} else {
		jsonData, err = json.Marshal(param)
	}

	if err != nil {
		fmt.Fprintf(out, "Error converting SSMParameter to JSON: %v\n", err)

		return
	}

	fmt.Fprintln(out, string(jsonData))
}

// printText is a helper function to print an SSMParameter in text format.
func printText(out io.Writer, param SSMParameter, hideValue bool) {
	printTextIfNotEmpty(out, "AllowedPattern", param.AllowedPattern)
	fmt.Fprintf(out, "ARN: %s\n", param.ARN)
	fmt.Fprintf(out, "DataType: %s\n", param.DataType)
	printTextIfNotEmpty(out, "Description", param.Description)
	printTextIfNotEmpty(out, "Error", param.Error)
	printTextIfNotEmpty(out, "KeyID", param.KeyID)
	fmt.Fprintf(out, "LastModifiedDate: %s\n", param.LastModifiedDate)
	printTextIfNotEmpty(out, "LastModifiedUser", param.LastModifiedUser)
	fmt.Fprintf(out, "Name: %s\n", param.Name)
	printTextIfNotEmpty(out, "Policies", param.Policies)
	printTextIfNotEmpty(out, "Tier", string(param.Tier))
	fmt.Fprintf(out, "Type: %s\n", param.Type)

	if !hideValue {
		fmt.Fprintf(out, "Value: %s\n", param.Value)
	}

	fmt.Fprintf(out, "Version: %d\n", param.Version)
}

// printTextIfNotEmpty is a helper function to print a field if it is not empty.
func printTextIfNotEmpty(out io.Writer, label, value string) {
	if value != "" {
		fmt.Fprintf(out, "%s: %s\n", label, value)
	}
}

// SSMClient returns the authenticated SSM client that can be passed to the various SSM* Functions.
func SSMClient(cfg aws.Config) *ssm.Client {
	return ssm.NewFromConfig(cfg)
}

// SSMDelete deletes a parameter by name from the SSM parameter store.
func SSMDelete(ctx context.Context, ssmClient SSMClientInterface, name string) error {
	_, err := ssmClient.DeleteParameter(ctx, &ssm.DeleteParameterInput{Name: aws.String(name)})
	if err != nil {
		return fmt.Errorf("%w: %w", NewParameterDeleteError(name), err)
	}

	return nil
}

// SSMDescribeParameter fills in the fields of param for the named SSM parameter that the GetParameter() call does
// not cover.
// If there is no encryption key because the parameter is a String, then the key ID will be an empty string.
func SSMDescribeParameter(ctx context.Context, ssmClient SSMClientInterface, name string, param *SSMParameter) error {
	output, err := ssmClient.DescribeParameters(ctx, &ssm.DescribeParametersInput{
		ParameterFilters: []types.ParameterStringFilter{
			{
				Key:    aws.String("Name"),
				Option: aws.String("Equals"),
				Values: []string{name},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("%w: %w", NewParameterDescribeError(name), err)
	}

	if len(output.Parameters) != 1 {
		return fmt.Errorf(
			"%w: %w", NewParameterDescribeError(name), NewOneParameterError(len(output.Parameters)),
		)
	}

	metadata := output.Parameters[0]

	param.AllowedPattern = aws.ToString(metadata.AllowedPattern)
	param.Description = aws.ToString(metadata.Description)

	if metadata.Type == types.ParameterTypeSecureString {
		param.KeyID = aws.ToString(metadata.KeyId)
	}

	param.LastModifiedUser = aws.ToString(metadata.LastModifiedUser)

	// metadata.Policies is of type []types.ParameterInlinePolicy.
	// We need to take the policy text components to build a JSON array.
	if len(metadata.Policies) > 0 {
		var jsonArray []string

		for _, policy := range metadata.Policies {
			jsonArray = append(jsonArray, aws.ToString(policy.PolicyText))
		}

		param.Policies = "[" + strings.Join(jsonArray, ",") + "]"
	}

	param.Tier = metadata.Tier

	return nil
}

// SSMGet returns a populated SSMParameter structure populated with details of a named SSM parameter from the
// GetParameter() call, and optionally the DescribeParameter() call.
func SSMGet(ctx context.Context, ssmClient SSMClientInterface, name string, describe bool) (SSMParameter, error) {
	var param SSMParameter

	grp := new(errgroup.Group)

	grp.Go(func() error {
		output, err := ssmClient.GetParameter(ctx, &ssm.GetParameterInput{
			Name:           aws.String(name),
			WithDecryption: aws.Bool(true),
		})
		if err != nil {
			param.Error = fmt.Sprint(err)

			output, err = ssmClient.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(name)})
			if err != nil {
				return fmt.Errorf("%w: %w", NewParameterGetError(name), err)
			}
			// Clear the value since it failed to decrypt.
			output.Parameter.Value = aws.String("")
		}

		param.ARN = aws.ToString(output.Parameter.ARN)

		// For some reason some SSM parameters had no data type set... These seem to show in the GUI as text.
		if output.Parameter.DataType == nil {
			param.DataType = "text"
		} else {
			param.DataType = aws.ToString(output.Parameter.DataType)
		}

		param.LastModifiedDate = aws.ToTime(output.Parameter.LastModifiedDate)
		param.Name = aws.ToString(output.Parameter.Name)
		param.Type = string(output.Parameter.Type)
		param.Value = aws.ToString(output.Parameter.Value)
		param.Version = output.Parameter.Version

		return nil
	})

	if describe {
		grp.Go(func() error {
			return SSMDescribeParameter(ctx, ssmClient, name, &param)
		})
	}

	err := grp.Wait()
	if err != nil {
		return SSMParameter{}, err //nolint:wrapcheck // The goroutines' errors already have context.
	}

	return param, nil
}

// SSMList returns a list of parameters below a path in the SSM parameter store.
// It can optionally recurse through the paths below the supplied path.
// If the `full` parameter (for full details) is true, it'll describe the parameter to get extra attributes.
func SSMList(
	ctx context.Context, ssmClient SSMClientInterface, path string, recursive, full bool,
) ([]SSMParameter, error) {
	paginator := ssm.NewGetParametersByPathPaginator(ssmClient, &ssm.GetParametersByPathInput{
		Path:           aws.String(path),
		Recursive:      aws.Bool(recursive),
		WithDecryption: aws.Bool(true),
	})

	var params []SSMParameter

	for paginator.HasMorePages() {
		output, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w : %w", errParameterGetByPath, err)
		}

		for _, param := range output.Parameters {
			params = append(params, SSMParameter{
				ARN:              aws.ToString(param.ARN),
				DataType:         aws.ToString(param.DataType),
				LastModifiedDate: aws.ToTime(param.LastModifiedDate),
				Name:             aws.ToString(param.Name),
				Type:             string(param.Type),
				Value:            aws.ToString(param.Value),
				Version:          param.Version,
			})
		}
	}

	// If we don't want full details, return the parameters now.
	if !full {
		return params, nil
	}

	return ssmDescribeAll(ctx, ssmClient, params)
}

// SSMListSafeDecrypt returns a list of parameters below a path in the SSM parameter store.
// It can optionally recurse through the paths below the supplied path.
// If the `full` parameter (for full details) is true, it'll describe the parameter to get extra attributes.
// This function differs from SSMList in that it retrieves parameters unencrypted then tries to decrypt them
// separately This allows it to handle decryption errors like when the decryption key has been deleted.
func SSMListSafeDecrypt(
	ctx context.Context, ssmClient SSMClientInterface, path string, recursive, full bool,
) ([]SSMParameter, error) {
	paginator := ssm.NewGetParametersByPathPaginator(ssmClient, &ssm.GetParametersByPathInput{
		Path:      aws.String(path),
		Recursive: aws.Bool(recursive),
	})

	var params []SSMParameter

	for paginator.HasMorePages() {
		output, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w : %w", errParameterGetByPath, err)
		}

		for _, param := range output.Parameters {
			parameter := SSMParameter{
				ARN:              aws.ToString(param.ARN),
				DataType:         aws.ToString(param.DataType),
				LastModifiedDate: aws.ToTime(param.LastModifiedDate),
				Name:             aws.ToString(param.Name),
				Type:             string(param.Type),
				Version:          param.Version,
			}

			if types.ParameterType(parameter.Type) == types.ParameterTypeSecureString {
				par, err := SSMGet(ctx, ssmClient, parameter.Name, false)
				if err != nil {
					parameter.Error = fmt.Sprint(err)
				} else {
					parameter.Error = par.Error
					parameter.Value = par.Value
				}
			} else {
				parameter.Value = aws.ToString(param.Value)
			}

			params = append(params, parameter)
		}
	}

	// If we don't want full details, return the parameters now.
	if !full {
		return params, nil
	}

	return ssmDescribeAll(ctx, ssmClient, params)
}

// ssmDescribeAll describes each parameter in parallel to add its extra attributes, limiting how many SSM API calls
// run at once.
func ssmDescribeAll(
	ctx context.Context, ssmClient SSMClientInterface, params []SSMParameter,
) ([]SSMParameter, error) {
	grp := new(errgroup.Group)
	grp.SetLimit(ssmConcurrencyLimit)

	for idx := range params {
		grp.Go(func() error {
			return SSMDescribeParameter(ctx, ssmClient, params[idx].Name, &params[idx])
		})
	}

	err := grp.Wait()
	if err != nil {
		return nil, err //nolint:wrapcheck // The goroutines' errors already have context.
	}

	return params, nil
}

// SSMPut creates or updates a parameter in the SSM Parameter store.
// The name and value comes from a populated SSMParameter struct that is passed to it.
// If the Type is `SecureString` then it is expected that there is a encryption key ID being passed as well.
func SSMPut(ctx context.Context, ssmClient SSMClientInterface, param *SSMParameter) (int64, error) {
	input := &ssm.PutParameterInput{
		Name:      aws.String(param.Name),
		Overwrite: aws.Bool(true),
		Type:      types.ParameterType(param.Type),
		Value:     aws.String(param.Value),
	}

	if param.AllowedPattern != "" {
		input.AllowedPattern = aws.String(param.AllowedPattern)
	}

	if param.DataType != "" {
		input.DataType = aws.String(param.DataType)
	}

	if param.Description != "" {
		input.Description = aws.String(param.Description)
	}

	if param.Policies != "" {
		input.Policies = aws.String(param.Policies)
	}

	if param.Tier != "" {
		input.Tier = param.Tier
	}

	if types.ParameterType(param.Type) == types.ParameterTypeSecureString {
		input.KeyId = aws.String(param.KeyID)
	}

	output, err := ssmClient.PutParameter(ctx, input)
	if err != nil {
		return -1, fmt.Errorf("%w: %w", NewParameterPutError(param.Name), err)
	}

	return output.Version, nil
}
