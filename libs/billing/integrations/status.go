package integrations

import (
	"context"
	"errors"

	"github.com/tanvoxyz/tanvo/libs/core"
	"github.com/tanvoxyz/tanvo/libs/core/integration"
)

// ConnectionStatus is whether an integration can call its provider, read
// from what is stored, without calling the provider. lago-api reports no
// connection status; Tanvo addition.
type ConnectionStatus string

// ConnectionStatus values.
const (
	// StatusConnected: the integration holds what its calls need.
	StatusConnected ConnectionStatus = "connected"
	// StatusAuthorizationRequired: the integration of an OAuth provider
	// (Xero, HubSpot, GoCardless) holds no grant yet; the merchant must
	// complete the provider's consent.
	StatusAuthorizationRequired ConnectionStatus = "authorization_required"
	// StatusMisconfigured: the adapter refuses the stored settings or
	// credentials, as it would on an update.
	StatusMisconfigured ConnectionStatus = "misconfigured"
)

// Secrets holding an OAuth 2.0 grant, as the OAuth adapters store them.
const (
	keyAccessToken  = "access_token"
	keyRefreshToken = "refresh_token"
)

// Status returns the connection status of i.
func (s *Service) Status(ctx context.Context, i *integration.Integration) (ConnectionStatus, error) {
	secrets, err := s.secrets(ctx, i)
	if err != nil {
		return "", err
	}
	if oauthProvider(i.Provider) && secrets[keyAccessToken] == "" && secrets[keyRefreshToken] == "" {
		return StatusAuthorizationRequired, nil
	}
	var ve *core.ValidationError
	switch err := s.validateConnection(i, secrets); {
	case errors.As(err, &ve):
		return StatusMisconfigured, nil
	case err != nil:
		return "", err
	}
	return StatusConnected, nil
}
