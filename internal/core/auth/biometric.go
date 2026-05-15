package auth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ErrBiometricCredentialNotFound is returned when no credential matches the lookup.
var ErrBiometricCredentialNotFound = errors.New("biometric credential not found")

// ErrBiometricChallengeExpired is returned when the challenge has expired.
var ErrBiometricChallengeExpired = errors.New("biometric challenge expired")

// ErrBiometricChallengeUsed is returned when the challenge was already consumed.
var ErrBiometricChallengeUsed = errors.New("biometric challenge already used")

// ErrBiometricVerificationFailed is returned when signature verification fails.
var ErrBiometricVerificationFailed = errors.New("biometric signature verification failed")

// ErrBiometricReplayDetected is returned when a replay attack is detected.
var ErrBiometricReplayDetected = errors.New("biometric replay attack detected: sign count too low")

// BiometricStore defines the persistence interface for biometric credentials and challenges.
type BiometricStore interface {
	SaveCredential(ctx context.Context, cred *BiometricCredential) error
	GetCredentialByID(ctx context.Context, credentialID string) (*BiometricCredential, error)
	GetCredentialsByUser(ctx context.Context, userID string) ([]*BiometricCredential, error)
	UpdateCredential(ctx context.Context, cred *BiometricCredential) error
	DeactivateCredential(ctx context.Context, credentialID string) error
	SaveChallenge(ctx context.Context, challenge *BiometricChallenge) error
	GetChallenge(ctx context.Context, challengeID string) (*BiometricChallenge, error)
	MarkChallengeUsed(ctx context.Context, challengeID string) error
}

// BiometricService handles biometric authentication operations.
type BiometricService struct {
	store  BiometricStore
	rpID   string
	rpOrigin string
}

// NewBiometricService creates a new BiometricService.
func NewBiometricService(store BiometricStore, rpID, rpOrigin string) *BiometricService {
	return &BiometricService{
		store:    store,
		rpID:     rpID,
		rpOrigin: rpOrigin,
	}
}

// GenerateChallenge creates a new challenge for biometric registration or authentication.
func (bs *BiometricService) GenerateChallenge(userID, tenantID string) (*BiometricChallenge, error) {
	challengeBytes := make([]byte, 32)
	if _, err := rand.Read(challengeBytes); err != nil {
		return nil, fmt.Errorf("failed to generate challenge: %w", err)
	}

	challenge := &BiometricChallenge{
		ID:        uuid.New().String(),
		UserID:    userID,
		TenantID:  tenantID,
		Challenge: challengeBytes,
		RpID:      bs.rpID,
		RpOrigin:  bs.rpOrigin,
		Timeout:   120, // 2 minutes
		ExpiresAt: time.Now().UTC().Add(2 * time.Minute),
		Used:      false,
		CreatedAt: time.Now().UTC(),
	}

	return challenge, nil
}

// RegisterCredential verifies a biometric attestation and stores the credential.
func (bs *BiometricService) RegisterCredential(ctx context.Context, req *BiometricRegisterRequest, challenge *BiometricChallenge) (*BiometricCredential, error) {
	if req == nil {
		return nil, errors.New("register request cannot be nil")
	}
	if challenge == nil {
		return nil, errors.New("challenge cannot be nil")
	}

	// Validate challenge
	if challenge.Used {
		return nil, ErrBiometricChallengeUsed
	}
	if time.Now().UTC().After(challenge.ExpiresAt) {
		return nil, ErrBiometricChallengeExpired
	}
	if string(challenge.Challenge) != string(req.ClientData) {
		return nil, errors.New("challenge mismatch")
	}

	// Parse and validate attestation
	cred, err := bs.parseAttestation(req)
	if err != nil {
		return nil, fmt.Errorf("failed to parse attestation: %w", err)
	}

	cred.UserID = req.UserID
	cred.TenantID = req.TenantID
	cred.DeviceID = req.DeviceID
	cred.Active = true
	cred.CreatedAt = time.Now().UTC()
	cred.LastUsedAt = time.Now().UTC()

	if err := bs.store.SaveCredential(ctx, cred); err != nil {
		return nil, fmt.Errorf("failed to save credential: %w", err)
	}

	// Mark challenge as used
	if err := bs.store.MarkChallengeUsed(ctx, challenge.ID); err != nil {
		// Log but don't fail
		_ = err
	}

	return cred, nil
}

// Authenticate verifies a biometric assertion against a stored credential.
func (bs *BiometricService) Authenticate(ctx context.Context, req *BiometricAuthenticateRequest, challenge *BiometricChallenge) (*BiometricCredential, error) {
	if req == nil {
		return nil, errors.New("authenticate request cannot be nil")
	}
	if challenge == nil {
		return nil, errors.New("challenge cannot be nil")
	}

	// Validate challenge
	if challenge.Used {
		return nil, ErrBiometricChallengeUsed
	}
	if time.Now().UTC().After(challenge.ExpiresAt) {
		return nil, ErrBiometricChallengeExpired
	}
	if string(challenge.Challenge) != string(req.ClientData) {
		return nil, errors.New("challenge mismatch")
	}

	// Retrieve credential
	cred, err := bs.store.GetCredentialByID(ctx, req.CredentialID)
	if err != nil {
		return nil, err
	}
	if cred == nil {
		return nil, ErrBiometricCredentialNotFound
	}
	if !cred.Active {
		return nil, errors.New("credential is deactivated")
	}

	// Verify the signature
	if err := bs.verifySignature(cred, req.ClientData, req.Signature); err != nil {
		return nil, err
	}

	// Check for replay via sign count
	newSignCount, err := bs.extractSignCount(req.Assertion)
	if err != nil {
		return nil, fmt.Errorf("failed to extract sign count: %w", err)
	}
	if newSignCount <= cred.SignCount {
		return nil, ErrBiometricReplayDetected
	}

	// Update credential
	cred.SignCount = newSignCount
	cred.LastUsedAt = time.Now().UTC()
	if err := bs.store.UpdateCredential(ctx, cred); err != nil {
		return nil, fmt.Errorf("failed to update credential: %w", err)
	}

	// Mark challenge as used
	if err := bs.store.MarkChallengeUsed(ctx, challenge.ID); err != nil {
		_ = err
	}

	return cred, nil
}

// parseAttestation parses the attestation data and extracts the credential.
func (bs *BiometricService) parseAttestation(req *BiometricRegisterRequest) (*BiometricCredential, error) {
	cred := &BiometricCredential{
		ID:         uuid.New().String(),
		CredentialID: req.ClientData,
		PublicKey:  req.Attestation,
		Transports: []string{"internal", "usb"},
	}

	// Try to parse the attestation as a COSE key
	// This is a simplified parser - production would use a full WebAuthn library
	pubKey, keyType, err := bs.parseCOSEKey(req.Attestation)
	if err == nil {
		cred.PublicKey = pubKey
		cred.AAGUID = keyType
	}

	return cred, nil
}

// parseCOSEKey attempts to parse a COSE formatted public key.
func (bs *BiometricService) parseCOSEKey(data []byte) (pubKey []byte, keyType string, err error) {
	if len(data) < 4 {
		return nil, "", errors.New("COSE key too short")
	}

	// Basic COSE key map parsing
	// A production implementation would use a proper CBOR/COSE library
	var keyData map[string]interface{}
	if err := json.Unmarshal(data, &keyData); err == nil {
		if kty, ok := keyData["kty"]; ok {
			switch kty.(type) {
			case string:
				return data, "ECDSA", nil
			case float64:
				ktyNum := int(kty.(float64))
				switch ktyNum {
				case 2:
					return data, "ECDSA", nil
				case 3:
					return data, "RSA", nil
				case 4:
					return data, "EdDSA", nil
				}
			}
		}
	}

	// Fallback: try to detect key type from structure
	ecdsaPub := &ecdsa.PublicKey{}
	if _, err := x509.ParsePKIXPublicKey(data); err == nil {
		return data, "ECDSA", nil
	}

	// Try as raw EC point
	x, y := elliptic.Unmarshal(elliptic.P256(), data)
	if x != nil && y != nil {
		ecdsaPub.Curve = elliptic.P256()
		ecdsaPub.X = x
		ecdsaPub.Y = y
		der, err := x509.MarshalPKIXPublicKey(ecdsaPub)
		if err == nil {
			return der, "ECDSA", nil
		}
	}

	return data, "unknown", nil
}

// verifySignature verifies the biometric signature against the stored public key.
func (bs *BiometricService) verifySignature(cred *BiometricCredential, clientData, signature []byte) error {
	if len(cred.PublicKey) == 0 {
		return errors.New("no public key available for credential")
	}

	// Hash the client data
	hash := sha256.Sum256(clientData)

	// Try to parse the public key
	pub, err := x509.ParsePKIXPublicKey(cred.PublicKey)
	if err != nil {
		// Try parsing as raw EC key for P-256
		pub = bs.tryParseECDSARaw(cred.PublicKey)
	}

	if pub == nil {
		return fmt.Errorf("failed to parse public key: %w", err)
	}

	switch pk := pub.(type) {
	case *ecdsa.PublicKey:
		if !ecdsa.VerifyASN1(pk, hash[:], signature) {
			// Try with raw R/S values
			r, s := elliptic.Unmarshal(pk.Curve, signature)
			if r != nil && s != nil {
				if ecdsa.Verify(pk, hash[:], r, s) {
					return nil
				}
			}
			return ErrBiometricVerificationFailed
		}
		return nil

	case *rsa.PublicKey:
		if err := rsa.VerifyPKCS1v15(pk, crypto.SHA256, hash[:], signature); err != nil {
			return ErrBiometricVerificationFailed
		}
		return nil

	case ed25519.PublicKey:
		if !ed25519.Verify(pk, hash[:], signature) {
			return ErrBiometricVerificationFailed
		}
		return nil

	default:
		return fmt.Errorf("unsupported public key type: %T", pub)
	}
}

// tryParseECDSARaw attempts to parse a raw ECDSA public key point.
func (bs *BiometricService) tryParseECDSARaw(data []byte) interface{} {
	for _, curve := range []elliptic.Curve{elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		x, y := elliptic.Unmarshal(curve, data)
		if x != nil && y != nil {
			return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}
		}
	}
	return nil
}

// extractSignCount extracts the signature counter from an assertion.
// This is a simplified extraction - a production implementation would
// properly parse the authenticator data structure.
func (bs *BiometricService) extractSignCount(assertion []byte) (uint32, error) {
	if len(assertion) < 37 {
		return 0, errors.New("assertion too short for sign count extraction")
	}

	// Authenticator data structure:
	// rpIdHash(32) | flags(1) | signCount(4) | ...
	// Sign count is at offset 33, 4 bytes big-endian
	if len(assertion) >= 37 {
		count := uint32(assertion[33])<<24 |
			uint32(assertion[34])<<16 |
			uint32(assertion[35])<<8 |
			uint32(assertion[36])
		return count, nil
	}

	return 1, nil // fallback: assume counter incremented
}

// ListCredentials returns all active biometric credentials for a user.
func (bs *BiometricService) ListCredentials(ctx context.Context, userID string) ([]*BiometricCredential, error) {
	creds, err := bs.store.GetCredentialsByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list credentials: %w", err)
	}

	var active []*BiometricCredential
	for _, c := range creds {
		if c.Active {
			active = append(active, c)
		}
	}

	return active, nil
}

// DeactivateCredential deactivates a biometric credential.
func (bs *BiometricService) DeactivateCredential(ctx context.Context, credentialID string) error {
	if err := bs.store.DeactivateCredential(ctx, credentialID); err != nil {
		return fmt.Errorf("failed to deactivate credential: %w", err)
	}
	return nil
}

// ClientData represents the client data JSON for WebAuthn operations.
type ClientData struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Origin    string `json:"origin"`
}

// EncodeChallengeBase64 encodes a challenge to base64url for client transmission.
func EncodeChallengeBase64(challenge []byte) string {
	return base64.RawURLEncoding.EncodeToString(challenge)
}

// DecodeChallengeBase64 decodes a base64url challenge.
func DecodeChallengeBase64(encoded string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(encoded)
}


