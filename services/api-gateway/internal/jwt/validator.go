package jwt

import (
	"fmt"

	pkgjwt "github.com/fiscus/fiscus/pkg/jwt"
)

type Validator struct {
	manager *pkgjwt.Manager
}

func NewValidator(secret string) *Validator {
	return &Validator{
		manager: pkgjwt.NewManager(secret, 0, 0),
	}
}

func (v *Validator) Validate(token string) (userID, email, jti string, err error) {
	claims, err := v.manager.ParseAccessToken(token)
	if err != nil {
		return "", "", "", fmt.Errorf("invalid token")
	}
	return claims.UserID.String(), claims.Email, claims.ID, nil
}
