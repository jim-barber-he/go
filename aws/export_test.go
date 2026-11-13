package aws

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
)

// RefreshSSOToken exposes refreshSSOToken to the aws_test package.
func RefreshSSOToken(
	ctx context.Context, cache *SsoCacheData, ssooidcClient SSOOIDCClientInterface,
) (*SsoCacheData, error) {
	return refreshSSOToken(ctx, cache, ssooidcClient)
}

// SSOTokenWait exposes ssoTokenWait to the aws_test package.
func SSOTokenWait(
	ctx context.Context,
	ssooidcClient SSOOIDCClientInterface,
	registerClient *ssooidc.RegisterClientOutput,
	deviceAuth *ssooidc.StartDeviceAuthorizationOutput,
	timeout time.Duration,
	defaultInterval time.Duration,
	slowDown time.Duration,
) (*ssooidc.CreateTokenOutput, error) {
	return ssoTokenWait(ctx, ssooidcClient, registerClient, deviceAuth, timeout, defaultInterval, slowDown)
}
