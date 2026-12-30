/*
Package aws implements functions to interact with Amazon Web Services.
*/
package aws

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/ssocreds"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/google/uuid"
	"github.com/pkg/browser"
)

// How long to wait for the browser login in the PKCE flow.
const pkceLoginTimeout = 2 * time.Minute

// How often and for how long to poll for the token in the Device Authorization flow.
const (
	ssoTokenSlowDownIncrement = 5 * time.Second
	ssoTokenWaitInterval      = 2 * time.Second
	ssoTokenWaitTimeout       = time.Minute
)

// SSOOIDCClientInterface is the subset of the SSO OIDC client used by the SSO login functions.
type SSOOIDCClientInterface interface {
	CreateToken(
		ctx context.Context, params *ssooidc.CreateTokenInput, optFns ...func(*ssooidc.Options),
	) (*ssooidc.CreateTokenOutput, error)
	RegisterClient(
		ctx context.Context, params *ssooidc.RegisterClientInput, optFns ...func(*ssooidc.Options),
	) (*ssooidc.RegisterClientOutput, error)
	StartDeviceAuthorization(
		ctx context.Context, params *ssooidc.StartDeviceAuthorizationInput, optFns ...func(*ssooidc.Options),
	) (*ssooidc.StartDeviceAuthorizationOutput, error)
}

// LoginSessionDetails is for passing AWS Profile and Region options to the Login function.
type LoginSessionDetails struct {
	Profile string
	Region  string
}

// SsoCacheData is the AWS SSO token cache file format, as stored under ~/.aws/sso/cache by the AWS SDK and CLI.
type SsoCacheData struct {
	StartURL              string    `json:"startUrl"`
	Region                string    `json:"region"`
	AccessToken           string    `json:"accessToken"`
	ExpiresAt             time.Time `json:"expiresAt"`
	ClientID              string    `json:"clientId"`
	ClientSecret          string    `json:"clientSecret"`
	RegistrationExpiresAt time.Time `json:"registrationExpiresAt"`
	RefreshToken          string    `json:"refreshToken,omitempty"`
}

// WithSharedConfigProfileAndRegion is a helper function to construct functional options that sets Profile and Region
// on config.LoadOptions.
func WithSharedConfigProfileAndRegion(profile, region string) config.LoadOptionsFunc {
	return func(o *config.LoadOptions) error {
		o.Region = region
		o.SharedConfigProfile = profile

		return nil
	}
}

// LoadConfig is a helper function to load the AWS configuration with the provided details.
func LoadConfig(ctx context.Context, details *LoginSessionDetails) (aws.Config, error) {
	var (
		cfg aws.Config
		err error
	)

	switch {
	case details.Profile != "" && details.Region != "":
		cfg, err = config.LoadDefaultConfig(
			ctx, WithSharedConfigProfileAndRegion(details.Profile, details.Region),
		)
	case details.Profile != "":
		cfg, err = config.LoadDefaultConfig(ctx, config.WithSharedConfigProfile(details.Profile))
	case details.Region != "":
		cfg, err = config.LoadDefaultConfig(ctx, config.WithRegion(details.Region))
	default:
		cfg, err = config.LoadDefaultConfig(ctx)
	}

	if err != nil {
		return aws.Config{}, fmt.Errorf("%w: %w", errLoadConfig, err)
	}

	return cfg, nil
}

// Login gets a session to AWS, optionally specifying an AWS Profile & Region to use via the LoginSessionDetails option.
// If the session in the on-disk cache files are invalid, then perform the AWS SSO workflow to have the user login.
func Login(ctx context.Context, details *LoginSessionDetails, clientName string) (aws.Config, error) {
	// Load the AWS configuration based on the provided details.
	cfg, err := LoadConfig(ctx, details)
	if err != nil {
		return aws.Config{}, err
	}

	// Check if the AWS SSO session is valid.
	_, err = sts.NewFromConfig(cfg).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err == nil {
		// Session is valid.
		return cfg, nil
	}

	// Recurse from assumed roles to the parent role until we find the configuration containing the SSO login
	// details.
	sharedConfig, err := CheckSharedConfig(ctx, getSharedConfig(&cfg))
	if err != nil {
		return aws.Config{}, err
	}

	// Try to refresh token before full login.
	if cachedTokenValid(ctx, cfg, sharedConfig) {
		return cfg, nil
	}

	// Session is not valid, so need to perform an AWS SSO login.
	err = ssoLogin(ctx, cfg, sharedConfig, clientName)
	if err != nil {
		return aws.Config{}, fmt.Errorf("%w: %w", errSSOLogin, err)
	}

	/* I don't have to fetch cfg again. It seems independent of the SSO sign-in...
	   I can just return the one I got even if AWS SSO login hasn't been performed yet after an aws sso logout.
	   I've found out that all I need is to write that updated cache file above.
	   If I don't write the cache file then later calls result in errors like:
		   failed to refresh cached credentials, failed to read cached SSO token file,
		   open /home/jim/.aws/sso/cache/94c8c21d08740f5da9eaa38d1f175c592692f0d1.json:
		   no such file or directory

	cfg, err = config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Panic(err)
	}
	*/

	return cfg, nil
}

// cachedTokenValid reports whether the cached SSO token is still valid, refreshing it first if it has expired and has
// a refresh token.
func cachedTokenValid(ctx context.Context, cfg aws.Config, sharedConfig config.SharedConfig) bool {
	cachePath, err := GetCacheFilePath(sharedConfig.SSOSessionName, sharedConfig.SSOSession.SSOStartURL)
	if err != nil {
		return false
	}

	cache, err := ReadCacheFile(cachePath)
	if err != nil {
		return false
	}

	if !time.Now().UTC().After(cache.ExpiresAt) {
		return true
	}

	if cache.RefreshToken == "" {
		return false
	}

	refreshed, err := refreshSSOToken(ctx, cache, newSSOOIDCClient(cfg, sharedConfig))
	if err == nil {
		_ = WriteCacheFile(cachePath, refreshed)

		return true
	}

	if _, ok := errors.AsType[*types.InvalidGrantException](err); ok {
		log.Println("Token expired, falling back to login")
	} else {
		log.Printf("Token refresh failed, falling back to login: %v", err)
	}

	return false
}

// refreshSSOToken attempts to refresh the AWS SSO token using the refresh token stored in the cache.
func refreshSSOToken(
	ctx context.Context, cache *SsoCacheData, ssooidcClient SSOOIDCClientInterface,
) (*SsoCacheData, error) {
	token, err := ssooidcClient.CreateToken(ctx, &ssooidc.CreateTokenInput{
		ClientId:     aws.String(cache.ClientID),
		ClientSecret: aws.String(cache.ClientSecret),
		GrantType:    aws.String("refresh_token"),
		RefreshToken: aws.String(cache.RefreshToken),
	})
	if err != nil {
		return nil, fmt.Errorf("refresh token failed: %w", err)
	}

	cache.AccessToken = *token.AccessToken
	cache.ExpiresAt = time.Now().UTC().Add(time.Duration(token.ExpiresIn) * time.Second)

	if token.RefreshToken != nil {
		cache.RefreshToken = *token.RefreshToken
	}

	return cache, nil
}

// ssoLogin performs the workflow required for an AWS SSO login.
// It will open a web browser for the AWS SSO login flow.
// It tries the PKCE (Proof Key for Code Exchange) flow, and on failure, falls back to the Device Authorization flow.
// Once the user has performed the AWS SSO login, the details of the session are written to the same on-disk cache
// that the AWS CLI would write to. The AWS SDK uses this file automatically.
func ssoLogin(ctx context.Context, cfg aws.Config, sharedConfig config.SharedConfig, clientName string) error {
	// Try PKCE flow, and fall back to the device authorization flow if it fails.
	cacheData, err := ssoLoginWithPKCE(ctx, cfg, sharedConfig, clientName)
	if err != nil {
		log.Printf("PKCE login failed, falling back to device authorization flow: %v", err)

		cacheData, err = ssoLoginWithDeviceAuthorization(ctx, cfg, sharedConfig, clientName)
		if err != nil {
			return err
		}
	}

	cacheFilePath, err := GetCacheFilePath(sharedConfig.SSOSessionName, cacheData.StartURL)
	if err != nil {
		return fmt.Errorf("%w: %w", errGetCachePath, err)
	}

	err = WriteCacheFile(cacheFilePath, cacheData)
	if err != nil {
		return fmt.Errorf("%w: %w", errWriteCacheFile, err)
	}

	return nil
}

// newSSOOIDCClient returns an SSO OIDC client for the region of the SSO session, which can differ from the profile's.
func newSSOOIDCClient(cfg aws.Config, sharedConfig config.SharedConfig) *ssooidc.Client {
	return ssooidc.NewFromConfig(cfg, func(o *ssooidc.Options) {
		o.Region = sharedConfig.SSOSession.SSORegion
	})
}

// ssoLoginWithPKCE attempts to perform an AWS SSO login using the PKCE (Proof Key for Code Exchange) flow.
func ssoLoginWithPKCE(
	ctx context.Context, cfg aws.Config, sharedConfig config.SharedConfig, clientName string,
) (*SsoCacheData, error) {
	ssoStartURL := sharedConfig.SSOSession.SSOStartURL
	ssooidcClient := newSSOOIDCClient(cfg, sharedConfig)

	expectedState := uuid.NewString()

	serverCtx, stopServer := context.WithCancel(ctx)
	defer stopServer()

	redirectURI, resultChan, err := localCallbackServer(serverCtx, expectedState)
	if err != nil {
		return nil, err
	}

	registerClient, err := ssooidcClient.RegisterClient(ctx, &ssooidc.RegisterClientInput{
		ClientName:   aws.String(clientName),
		ClientType:   aws.String("public"),
		GrantTypes:   []string{"authorization_code", "refresh_token"},
		IssuerUrl:    aws.String(ssoStartURL),
		RedirectUris: []string{redirectURI},
		Scopes:       []string{"sso:account:access"},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRegisterClient, err)
	}

	codeVerifier := GenerateCodeVerifier()
	authURL := buildAuthURL(
		sharedConfig.SSOSession.SSORegion, *registerClient.ClientId, redirectURI, expectedState,
		GenerateCodeChallenge(codeVerifier),
	)

	fmt.Fprintf(os.Stderr, "Opening browser for login. If it doesn't open, go to:\n%s\n", authURL)

	err = browser.OpenURL(authURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errOpenBrowser, err)
	}

	code, err := waitForAuthCode(ctx, resultChan)
	if err != nil {
		return nil, err
	}

	// Create the OIDC token.
	token, err := ssooidcClient.CreateToken(ctx, &ssooidc.CreateTokenInput{
		ClientId:     registerClient.ClientId,
		ClientSecret: registerClient.ClientSecret,
		GrantType:    aws.String("authorization_code"),
		Code:         aws.String(code),
		RedirectUri:  aws.String(redirectURI),
		CodeVerifier: aws.String(codeVerifier),
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errGetToken, err)
	}

	return newSsoCacheData(sharedConfig, registerClient, token), nil
}

// buildAuthURL returns the URL of the AWS SSO authorization page that the user logs in with in the PKCE flow.
func buildAuthURL(region, clientID, redirectURI, state, codeChallenge string) string {
	return fmt.Sprintf(
		"https://oidc.%s.amazonaws.com/authorize"+
			"?response_type=code"+
			"&client_id=%s"+
			"&redirect_uri=%s"+
			"&state=%s"+
			"&code_challenge_method=S256"+
			"&scopes=%s"+
			"&code_challenge=%s",
		region,
		url.QueryEscape(clientID),
		url.QueryEscape(redirectURI),
		state,
		url.QueryEscape("sso:account:access"),
		codeChallenge,
	)
}

// waitForAuthCode waits for the local callback server to receive the authorization code after the user logs in.
// It gives up when ctx is cancelled or after pkceLoginTimeout.
func waitForAuthCode(ctx context.Context, resultChan <-chan callbackResult) (string, error) {
	select {
	case result := <-resultChan:
		if result.err != nil {
			return "", result.err
		}

		return result.code, nil
	case <-ctx.Done():
		return "", fmt.Errorf("%w: %w", errBrowserLogin, context.Cause(ctx))
	case <-time.After(pkceLoginTimeout):
		return "", ErrSSOTimeout
	}
}

// newSsoCacheData returns the cache file data for a newly created token.
func newSsoCacheData(
	sharedConfig config.SharedConfig,
	registerClient *ssooidc.RegisterClientOutput,
	token *ssooidc.CreateTokenOutput,
) *SsoCacheData {
	var refreshToken string
	if token.RefreshToken != nil {
		refreshToken = *token.RefreshToken
	}

	return &SsoCacheData{
		StartURL:              sharedConfig.SSOSession.SSOStartURL,
		Region:                sharedConfig.SSOSession.SSORegion,
		AccessToken:           *token.AccessToken,
		ExpiresAt:             time.Unix(time.Now().Unix()+int64(token.ExpiresIn), 0).UTC(),
		ClientID:              *registerClient.ClientId,
		ClientSecret:          *registerClient.ClientSecret,
		RegistrationExpiresAt: time.Unix(registerClient.ClientSecretExpiresAt, 0).UTC(),
		RefreshToken:          refreshToken,
	}
}

// GenerateCodeVerifier creates a high-entropy PKCE code_verifier.
func GenerateCodeVerifier() string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"

	const strLen = 64

	char := make([]byte, strLen)
	for idx := range char {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			log.Panicf("failed to generate random index: %v", err)
		}

		char[idx] = charset[num.Int64()]
	}

	return string(char)
}

// GenerateCodeChallenge creates a PKCE code_challenge from the code_verifier using SHA-256 hashing.
func GenerateCodeChallenge(verifier string) string {
	hash := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(hash[:])
}

// callbackResult is the authorization code, or the error, from the browser login's callback.
type callbackResult struct {
	code string
	err  error
}

// localCallbackServer starts a local HTTP server to handle the callback from the AWS SSO login.
// It listens on a random port and returns the redirect URI and a channel to receive the callback's result.
// The server is closed when ctx is done.
func localCallbackServer(ctx context.Context, expectedState string) (string, <-chan callbackResult, error) {
	const httpReadTimeout = 5 * time.Second

	var lc net.ListenConfig

	resultChan := make(chan callbackResult, 1)

	// Create a TCP listener on 127.0.0.1 on a random unused port.
	listener, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", errStartListener, err)
	}

	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()

		return "", nil, errListenerAddr
	}

	redirectURI := fmt.Sprintf("http://127.0.0.1:%d/oauth/callback", addr.Port)

	mux := http.NewServeMux()
	server := &http.Server{Handler: mux, ReadHeaderTimeout: httpReadTimeout}

	mux.HandleFunc("/oauth/callback", callbackHandler(expectedState, resultChan))

	go func() {
		<-ctx.Done()

		err := server.Close()
		if err != nil {
			log.Printf("error closing local callback server: %v", err)
		}
	}()

	go func() {
		err := server.Serve(listener)
		if err != nil {
			if !errors.Is(err, http.ErrServerClosed) {
				log.Printf("error with local callback server: %v", err)
			}
		}
	}()

	return redirectURI, resultChan, nil
}

// callbackHandler handles the browser login's redirect back to the local callback server.
// It sends the authorization code, or an error if there is none, on resultChan.
func callbackHandler(expectedState string, resultChan chan<- callbackResult) http.HandlerFunc {
	return func(writer http.ResponseWriter, reader *http.Request) {
		state := reader.URL.Query().Get("state")
		if state != expectedState {
			http.Error(writer, "State mismatch", http.StatusBadRequest)
			//nolint:gosec // %q escapes the value.
			log.Printf("State mismatch: expected %q, got %q", expectedState, state)

			return
		}

		var result callbackResult

		code := reader.URL.Query().Get("code")
		if code != "" {
			fmt.Fprintln(writer, "Login successful. You may now close this window.")

			result.code = code
		} else {
			http.Error(writer, "No code found", http.StatusBadRequest)

			result.err = newBrowserLoginError(reader.URL.Query().Get("error"))
		}

		select {
		case resultChan <- result:
		default:
		}
	}
}

// ssoLoginWithDeviceAuthorization attempts to perform an AWS SSO login using the Device-Authorization flow.
func ssoLoginWithDeviceAuthorization(
	ctx context.Context, cfg aws.Config, sharedConfig config.SharedConfig, clientName string,
) (*SsoCacheData, error) {
	ssoStartURL := sharedConfig.SSOSession.SSOStartURL
	ssooidcClient := newSSOOIDCClient(cfg, sharedConfig)

	registerClient, err := ssooidcClient.RegisterClient(ctx, &ssooidc.RegisterClientInput{
		ClientName: aws.String(clientName),
		ClientType: aws.String("public"),
		Scopes:     []string{"sso-portal:*"},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRegisterClient, err)
	}

	deviceAuth, err := ssooidcClient.StartDeviceAuthorization(ctx, &ssooidc.StartDeviceAuthorizationInput{
		ClientId:     registerClient.ClientId,
		ClientSecret: registerClient.ClientSecret,
		StartUrl:     aws.String(ssoStartURL),
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errStartDeviceAuth, err)
	}

	authURL := aws.ToString(deviceAuth.VerificationUriComplete)
	fmt.Fprintf(os.Stderr, "If your browser doesn't open, then open the following URL:\n%s\n\n", authURL)

	err = browser.OpenURL(authURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errOpenBrowser, err)
	}

	// Wait a while for the browser login to be completed.
	token, err := ssoTokenWait(
		ctx, ssooidcClient, registerClient, deviceAuth,
		ssoTokenWaitTimeout, ssoTokenWaitInterval, ssoTokenSlowDownIncrement,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errGetToken, err)
	}

	return newSsoCacheData(sharedConfig, registerClient, token), nil
}

// ssoTokenWait polls for the token in the Device Authorization flow after the user has logged in via the web browser.
// It polls at the interval returned by StartDeviceAuthorization, or every defaultInterval if none was returned, until
// timeout. Each SlowDownException increases the interval by slowDown.
func ssoTokenWait(
	ctx context.Context,
	ssooidcClient SSOOIDCClientInterface,
	registerClient *ssooidc.RegisterClientOutput,
	deviceAuth *ssooidc.StartDeviceAuthorizationOutput,
	timeout time.Duration,
	defaultInterval time.Duration,
	slowDown time.Duration,
) (*ssooidc.CreateTokenOutput, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, timeout, ErrSSOTimeout)
	defer cancel()

	interval := defaultInterval
	if deviceAuth.Interval > 0 {
		interval = time.Duration(deviceAuth.Interval) * time.Second
	}

	input := &ssooidc.CreateTokenInput{
		ClientId:     registerClient.ClientId,
		ClientSecret: registerClient.ClientSecret,
		DeviceCode:   deviceAuth.DeviceCode,
		GrantType:    aws.String("urn:ietf:params:oauth:grant-type:device_code"),
	}

	for {
		token, err := ssooidcClient.CreateToken(ctx, input)
		if err == nil {
			return token, nil
		}

		if _, ok := errors.AsType[*types.SlowDownException](err); ok {
			interval += slowDown
		} else if _, ok := errors.AsType[*types.AuthorizationPendingException](err); !ok && ctx.Err() == nil {
			return nil, fmt.Errorf("%w: %w", errCreateToken, err)
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %w", errCreateToken, context.Cause(ctx))
		case <-time.After(interval):
		}
	}
}

// CheckSharedConfig checks for a valid shared config from the user's AWS Profile to see if it has valid SSO session
// details. If not, and it references a source profile, then load that and call this function again (recurse) to
// check that, and so on. Eventually you'll hit a valid profile, or you'll get to the top-level where there is no
// valid SSO session details at which point it has to give up.
func CheckSharedConfig(ctx context.Context, sharedConfig config.SharedConfig) (config.SharedConfig, error) {
	if sharedConfig.SSOSession != nil {
		return sharedConfig, nil
	}

	if sharedConfig.SourceProfileName == "" {
		return config.SharedConfig{}, errNoSSOProfile
	}

	// Check the source profile.
	cfg, err := config.LoadDefaultConfig(ctx, config.WithSharedConfigProfile(sharedConfig.SourceProfileName))
	if err != nil {
		return config.SharedConfig{}, fmt.Errorf(
			"%w %s: %w", errLoadSourceProfile, sharedConfig.SourceProfileName, err,
		)
	}

	return CheckSharedConfig(ctx, getSharedConfig(&cfg))
}

// getSharedConfig extracts the shared config from the slice of interfaces contained in the aws.Config struct.
func getSharedConfig(cfg *aws.Config) config.SharedConfig {
	for _, cs := range cfg.ConfigSources {
		// Use type assertion to match the interface that is of type `config.SharedConfig`.
		if sc, ok := cs.(config.SharedConfig); ok {
			return sc
		}
	}

	return config.SharedConfig{}
}

// GetCacheFilePath returns the on-disk path of the cache file containing the AWS SSO session credentials.
func GetCacheFilePath(ssoSessionName, ssoStartURL string) (string, error) {
	var (
		cacheFilePath string
		err           error
	)

	// Determine the cache file path based on the provided SSO session name or start URL.
	if ssoSessionName != "" {
		cacheFilePath, err = ssocreds.StandardCachedTokenFilepath(ssoSessionName)
	} else {
		cacheFilePath, err = ssocreds.StandardCachedTokenFilepath(ssoStartURL)
	}

	if err != nil {
		return "", fmt.Errorf("%w: %w", errGetCachePath, err)
	}

	return cacheFilePath, nil
}

// ReadCacheFile reads the contents of the valid credentials from a file containing the results of an AWS SSO login.
// It is expected that the correct cache file path is passed in as retrieved via the GetCacheFilePath() function.
func ReadCacheFile(cacheFilePath string) (*SsoCacheData, error) {
	data, err := os.ReadFile(cacheFilePath) //nolint:gosec // G304: Potential file inclusion via variable.
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCacheFileRead, err)
	}

	var cache SsoCacheData

	err = json.Unmarshal(data, &cache)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnmarshalCacheFile, err)
	}

	return &cache, nil
}

// WriteCacheFile writes the contents of the valid credentials received after an AWS SSO login to a file.
// It is expected that the correct cache file path is passed in as retrieved via the GetCacheFilePath() function.
func WriteCacheFile(cacheFilePath string, cacheFileData *SsoCacheData) error {
	//nolint:gosec // The cache file must hold the token; it is 0600.
	marshaledJSON, err := json.Marshal(cacheFileData)
	if err != nil {
		return fmt.Errorf("%w: %w", errMarshalJSON, err)
	}

	dir, _ := path.Split(cacheFilePath)

	err = os.MkdirAll(dir, 0o700)
	if err != nil {
		return fmt.Errorf("%w: %w", NewCreateDirError(dir), err)
	}

	err = os.WriteFile(cacheFilePath, marshaledJSON, 0o600)
	if err != nil {
		return fmt.Errorf("%w: %w", NewWriteCacheFileError(cacheFilePath), err)
	}

	return nil
}
