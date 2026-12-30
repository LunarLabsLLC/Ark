package openid

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

const testCode = "ark-connection-test"

func (c *Client) Test(ctx context.Context, p Provider) error {
	d, err := c.read(ctx, p.Issuer)
	if err != nil {
		return err
	}
	if err := c.checkKeys(ctx, d.keysURL); err != nil {
		return err
	}
	_, err = d.client(p).Exchange(oidc.ClientContext(ctx, c.http), testCode, oauth2.VerifierOption(ProofFor(testCode).Verifier))
	if refused, answered := errors.AsType[*oauth2.RetrieveError](err); answered && refused.ErrorCode == "invalid_grant" {
		return nil
	} else if answered {
		return fault.New("the provider refused the client")
	}
	if err == nil {
		return fault.New("the provider accepted a code that it never gave out")
	}
	return fault.Wrap("check the client", err)
}

func (c *Client) checkKeys(ctx context.Context, address string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fault.Wrap("read the keys of the provider", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fault.Wrap("read the keys of the provider", err)
	}
	defer response.Body.Close()
	var set struct {
		Keys []struct {
			Type string `json:"kty"`
			Use  string `json:"use"`
		} `json:"keys"`
	}
	if response.StatusCode == http.StatusOK && json.NewDecoder(response.Body).Decode(&set) == nil {
		for _, key := range set.Keys {
			if key.Use != "enc" && (key.Type == "RSA" || key.Type == "EC" || key.Type == "OKP") {
				return nil
			}
		}
	}
	return fault.New("the provider publishes no usable keys")
}
