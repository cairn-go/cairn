package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/zitadel/oidc/v3/pkg/client/rp"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"golang.org/x/oauth2"
)

const (
	// providerTimeout limits each call to the identity provider: a browser waits for it.
	providerTimeout = 10 * time.Second
	// clockSkew is how far the provider's clock may be from ours. It is ASP.NET
	// Core's, hence ABP's.
	clockSkew = 5 * time.Minute
)

// ProviderConfig says how the identity provider knows the application.
type ProviderConfig struct {
	PublicURL    string
	Issuer       string
	ClientID     string
	ClientSecret string
}

// A provider is the application's side of the conversation with the identity
// provider: the authorization code flow of OpenID Connect, with PKCE.
type provider struct {
	config ProviderConfig
	client *http.Client

	mu    sync.Mutex
	party rp.RelyingParty // nil until the provider has answered
}

func newProvider(config ProviderConfig) *provider {
	return &provider{config: config, client: &http.Client{Timeout: providerTimeout}}
}

type nonceKey struct{}

// relyingParty asks the identity provider for its configuration, at the first call
// that it answers.
func (p *provider) relyingParty(ctx context.Context) (rp.RelyingParty, error) {
	if p.config == (ProviderConfig{}) {
		return nil, errors.New("the host has no identity provider")
	}
	p.mu.Lock()
	party := p.party
	p.mu.Unlock()
	if party != nil {
		return party, nil
	}
	// Without the lock: behind a provider that does not answer, users would queue.
	// Those who come at the same time ask the same question, and any answer will do.
	party, err := rp.NewRelyingPartyOIDC(ctx, p.config.Issuer, p.config.ClientID, p.config.ClientSecret,
		p.config.PublicURL+"/auth/callback", []string{oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail},
		rp.WithHTTPClient(p.client),
		rp.WithAuthStyle(oauth2.AuthStyleInHeader),
		rp.WithVerifierOpts(rp.WithNonce(func(ctx context.Context) string {
			nonce, _ := ctx.Value(nonceKey{}).(string)
			return nonce
		}), rp.WithIssuedAtOffset(clockSkew), rp.WithExpirationLeeway(clockSkew)),
	)
	if err != nil {
		return nil, fmt.Errorf("ask the identity provider for its configuration: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.party = party
	return party, nil
}

// loginPage returns the address where the user signs in.
func (p *provider) loginPage(ctx context.Context, state string, waiting attempt, selectAccount bool) (string, error) {
	party, err := p.relyingParty(ctx)
	if err != nil {
		return "", err
	}
	options := []rp.AuthURLOpt{
		rp.AuthURLOpt(rp.WithURLParam("nonce", waiting.Nonce)),
		rp.WithCodeChallenge(oidc.NewSHACodeChallenge(waiting.Verifier)),
	}
	if selectAccount {
		options = append(options, rp.WithPrompt(oidc.PromptSelectAccount))
	}
	return rp.AuthURL(state, party, options...), nil
}

// signedIn exchanges the code of a callback for what the identity provider says of
// the account, and the id token that proves it.
func (p *provider) signedIn(ctx context.Context, code string, waiting attempt) (info *oidc.UserInfo, idToken string, err error) {
	party, err := p.relyingParty(ctx)
	if err != nil {
		return nil, "", err
	}
	ctx = context.WithValue(ctx, nonceKey{}, waiting.Nonce)
	tokens, err := rp.CodeExchange[*oidc.IDTokenClaims](ctx, code, party, rp.WithCodeVerifier(waiting.Verifier))
	if err != nil {
		return nil, "", fmt.Errorf("exchange the code: %w", err)
	}
	info, err = rp.Userinfo[*oidc.UserInfo](ctx, tokens.AccessToken, tokens.Type(), tokens.IDTokenClaims.GetSubject(), party)
	if err != nil {
		return nil, "", accountError(err)
	}
	return info, tokens.IDToken, nil
}

// accountError says why the account could not be read. It keeps the text of an error
// only when that cannot quote the answer, which holds the user's name and email.
func accountError(err error) error {
	_, isNetwork := errors.AsType[*url.Error](err)
	_, isRefusal := errors.AsType[*oidc.Error](err)
	if isNetwork || isRefusal || errors.Is(err, rp.ErrUserInfoSubNotMatching) {
		return fmt.Errorf("read the account: %w", err)
	}
	return errors.New("read the account: the identity provider answered an error, or something else than an account")
}

// endOfSession returns the address where the browser ends the identity provider's
// session, then comes back to the application. The browser has to go there itself,
// since the provider knows the session by its own cookie.
func (p *provider) endOfSession(ctx context.Context, idToken string) (string, error) {
	party, err := p.relyingParty(ctx)
	if err != nil {
		return "", err
	}
	address, err := url.Parse(party.GetEndSessionEndpoint())
	if err != nil || address.Host == "" {
		return "", errors.New("the identity provider has no address to end a session")
	}
	query := address.Query()
	query.Set("client_id", p.config.ClientID)
	query.Set("post_logout_redirect_uri", p.config.PublicURL+"/")
	if idToken != "" {
		query.Set("id_token_hint", idToken)
	}
	address.RawQuery = query.Encode()
	return address.String(), nil
}
