package security

import (
	"fmt"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

func GenerateTOTPSecret(username, issuer string) (*otp.Key, error) {
	return totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: username,
	})
}

func ValidateTOTP(secret, code string) bool {
	return totp.Validate(code, secret)
}

func BuildProvisioningURI(secret *otp.Key) string {
	return secret.URL()
}

func PrettyTOTP(secret *otp.Key) string {
	return fmt.Sprintf("Secret: %s\nURI: %s", secret.Secret(), secret.URL())
}
