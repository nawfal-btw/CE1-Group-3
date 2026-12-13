package auth

import (
	"encoding/json"
	"fmt"

	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
)

const keyringService = "emergency-coordination-desktop"
const keyringUser = "oauth-token"

// TokenStore persists credentials in the operating system keychain, rather than a local file.
type TokenStore struct{}

func (TokenStore) Load() (*oauth2.Token, error) {
	raw, err := keyring.Get(keyringService, keyringUser)
	if err == keyring.ErrNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read saved session: %w", err)
	}
	var token oauth2.Token
	if err := json.Unmarshal([]byte(raw), &token); err != nil {
		return nil, fmt.Errorf("decode saved session: %w", err)
	}
	return &token, nil
}

func (TokenStore) Save(token *oauth2.Token) error {
	raw, err := json.Marshal(token)
	if err != nil {
		return err
	}
	return keyring.Set(keyringService, keyringUser, string(raw))
}

func (TokenStore) Clear() error {
	err := keyring.Delete(keyringService, keyringUser)
	if err == keyring.ErrNotFound {
		return nil
	}
	return err
}
