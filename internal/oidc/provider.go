package oidc

import (
	"context"
	"fmt"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/trashguy/simple-dms/internal/config"
)

type Provider struct {
	oauth2Config *oauth2.Config
	verifier     *gooidc.IDTokenVerifier
	provider     *gooidc.Provider
	groupsClaim  string
}

func NewProvider(ctx context.Context, cfg config.OIDCConfig) (*Provider, error) {
	provider, err := gooidc.NewProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("oidc provider discovery: %w", err)
	}

	oauth2Cfg := &oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		RedirectURL:  cfg.RedirectURL,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{gooidc.ScopeOpenID, "profile", "email", "groups"},
	}

	verifier := provider.Verifier(&gooidc.Config{
		ClientID: cfg.ClientID,
	})

	return &Provider{
		oauth2Config: oauth2Cfg,
		verifier:     verifier,
		provider:     provider,
		groupsClaim:  cfg.GroupsClaim,
	}, nil
}

func (p *Provider) AuthCodeURL(state string) string {
	return p.oauth2Config.AuthCodeURL(state)
}

func (p *Provider) Exchange(ctx context.Context, code string) (*oauth2.Token, error) {
	return p.oauth2Config.Exchange(ctx, code)
}

type UserClaims struct {
	Subject     string
	Email       string
	DisplayName string
	Groups      []string
}

func (p *Provider) VerifyToken(ctx context.Context, rawIDToken string) (*UserClaims, error) {
	idToken, err := p.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, fmt.Errorf("verifying id token: %w", err)
	}

	var claims struct {
		Email  string   `json:"email"`
		Name   string   `json:"name"`
		Groups []string `json:"groups"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("parsing claims: %w", err)
	}

	// Try custom groups claim if configured
	if p.groupsClaim != "groups" {
		var customClaims map[string]interface{}
		if err := idToken.Claims(&customClaims); err == nil {
			if g, ok := customClaims[p.groupsClaim]; ok {
				if groups, ok := g.([]interface{}); ok {
					claims.Groups = make([]string, 0, len(groups))
					for _, group := range groups {
						if s, ok := group.(string); ok {
							claims.Groups = append(claims.Groups, s)
						}
					}
				}
			}
		}
	}

	return &UserClaims{
		Subject:     idToken.Subject,
		Email:       claims.Email,
		DisplayName: claims.Name,
		Groups:      claims.Groups,
	}, nil
}
