package aws

import (
	"errors"
	"fmt"
)

var (
	// ErrSSOTimeout is returned when an AWS SSO login is not completed in time.
	ErrSSOTimeout = errors.New("SSO login attempt timed out")

	errBrowserLogin       = errors.New("browser login failed")
	errCacheFileRead      = errors.New("failed to read cache file")
	errCacheFileWrite     = errors.New("failed to write cache file")
	errCreateToken        = errors.New("failed to create token")
	errDirCreate          = errors.New("failed to create directory")
	errGetCachePath       = errors.New("failed to get cache file path")
	errGetToken           = errors.New("failed to get token")
	errListenerAddr       = errors.New("callback server listener address is not TCP")
	errLoadConfig         = errors.New("failed to load AWS config")
	errLoadSourceProfile  = errors.New("failed to load source profile")
	errMarshalJSON        = errors.New("failed to marshal cache data to JSON")
	errNoSSOProfile       = errors.New("current AWS profile does not support AWS SSO")
	errOpenBrowser        = errors.New("failed to open browser for authentication")
	errParameterDelete    = errors.New("failed to delete parameter")
	errParameterDescribe  = errors.New("failed to describe parameter")
	errParameterGet       = errors.New("failed to get parameter")
	errParameterGetByPath = errors.New("failed to get parameters by path")
	errParameterPut       = errors.New("failed to put parameter")
	errParametersValidate = errors.New("failed to validate parameters")
	errRegisterClient     = errors.New("failed to register client")
	errSSOLogin           = errors.New("failed to perform AWS SSO login")
	errStartListener      = errors.New("failed to start local callback server")
	errStartDeviceAuth    = errors.New("failed to start device authorisation")
	errUnmarshalCacheFile = errors.New("failed to unmarshal cache file data")
	errWriteCacheFile     = errors.New("failed to write cache file")
)

// newBrowserLoginError creates a new error for a browser login callback that has no authorization code.
func newBrowserLoginError(oauthError string) error {
	if oauthError == "" {
		return fmt.Errorf("%w: no authorization code returned", errBrowserLogin)
	}

	return fmt.Errorf("%w: %s", errBrowserLogin, oauthError)
}

// NewCreateDirError creates a new error for directory creation failure.
func NewCreateDirError(directory string) error {
	return fmt.Errorf("%w: %s", errDirCreate, directory)
}

// NewOneParameterError creates a new error for invalid parameter count.
func NewOneParameterError(numParameters int) error {
	return fmt.Errorf("%w: expected 1 parameter, got %d", errParametersValidate, numParameters)
}

// NewParameterDeleteError creates a new error for parameter deletion failure.
func NewParameterDeleteError(parameter string) error {
	return fmt.Errorf("%w: %s", errParameterDelete, parameter)
}

// NewParameterDescribeError creates a new error for parameter description failure.
func NewParameterDescribeError(parameter string) error {
	return fmt.Errorf("%w: %s", errParameterDescribe, parameter)
}

// NewParameterGetError creates a new error for parameter retrieval failure.
func NewParameterGetError(parameter string) error {
	return fmt.Errorf("%w: %s", errParameterGet, parameter)
}

// NewParameterPutError creates a new error for parameter storage failure.
func NewParameterPutError(parameter string) error {
	return fmt.Errorf("%w: %s", errParameterPut, parameter)
}

// NewWriteCacheFileError creates a new error for failure to write to the cache file.
func NewWriteCacheFileError(file string) error {
	return fmt.Errorf("%w: %s", errCacheFileWrite, file)
}
