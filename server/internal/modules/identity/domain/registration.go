package domain

// VerifiedRegistration is produced only after an external identity provider has
// authenticated the subject. Provider-specific tokens never enter this value.
type VerifiedRegistration struct {
	Provider string
	Subject  string
	Account  string
}
