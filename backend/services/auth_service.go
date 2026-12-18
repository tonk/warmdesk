package services

import (
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/tonk/warmdesk/database"
	"github.com/tonk/warmdesk/models"
	"golang.org/x/crypto/bcrypt"
)

// BcryptCost is the cost factor for every stored password hash.
const BcryptCost = bcryptCost

const bcryptCost = 12

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
	ErrInvalidCreds = errors.New("invalid credentials")
)

type Claims struct {
	UserID     uint   `json:"user_id"`
	Username   string `json:"username"`
	GlobalRole string `json:"global_role"`
	MFAPending bool   `json:"mfa_pending,omitempty"`
	// Purpose restricts a token to a specific subsystem ("ws" | "media" | "passkey_reg" | "passkey_auth").
	// Empty = normal access token.
	Purpose        string `json:"purpose,omitempty"`
	PasskeySession string `json:"passkey_session,omitempty"`
	// TokenVersion (refresh tokens only) must equal User.TokenVersion for the
	// token to be accepted; see handlers.Refresh.
	TokenVersion int `json:"tv,omitempty"`
	jwt.RegisteredClaims
}

type AuthService struct {
	secret []byte
}

func NewAuthService(secret string) *AuthService {
	return &AuthService{secret: []byte(secret)}
}

func (s *AuthService) HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(hash), err
}

func (s *AuthService) CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *AuthService) IssueAccessToken(userID uint, username, role string) (string, error) {
	claims := Claims{
		UserID:     userID,
		Username:   username,
		GlobalRole: role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

func (s *AuthService) IssueRefreshToken(userID uint, username, role string) (string, error) {
	return s.IssueRefreshTokenVersion(userID, username, role, 0)
}

// IssueRefreshTokenVersion issues a refresh token bound to the user's current
// TokenVersion, so bumping that version revokes it.
func (s *AuthService) IssueRefreshTokenVersion(userID uint, username, role string, version int) (string, error) {
	claims := Claims{
		UserID:       userID,
		Username:     username,
		GlobalRole:   role,
		Purpose:      "refresh",
		TokenVersion: version,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(7 * 24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// IssueMFAToken returns a short-lived (5 min) JWT used only for the TOTP verification step.
func (s *AuthService) IssueMFAToken(userID uint, username string) (string, error) {
	claims := Claims{
		UserID:     userID,
		Username:   username,
		MFAPending: true,
		Purpose:    "mfa",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// GenerateTOTPSecret creates a new TOTP secret. Returns the base32 secret and the
// otpauth:// URI suitable for encoding as a QR code.
func (s *AuthService) GenerateTOTPSecret(username, issuer string) (secret, uri string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuer,
		AccountName: username,
	})
	if err != nil {
		return "", "", err
	}
	return key.Secret(), key.URL(), nil
}

// VerifyTOTP validates a 6-digit TOTP code against the given base32 secret.
// It does not stop replay; login paths use ConsumeTOTP.
func (s *AuthService) VerifyTOTP(secret, code string) bool {
	_, ok := MatchTOTPStep(secret, code, time.Now())
	return ok
}

// MatchTOTPStep returns the 30-second time step (now ±1 step, the same
// window as totp.Validate) whose code equals code.
func MatchTOTPStep(secret, code string, now time.Time) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return 0, false
	}
	step := now.Unix() / 30
	for _, d := range []int64{0, -1, 1} {
		want, err := totp.GenerateCodeCustom(secret, time.Unix((step+d)*30, 0).UTC(), totp.ValidateOpts{
			Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
		})
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step + d, true
		}
	}
	return 0, false
}

// ConsumeTOTP verifies code for the user and records its time step, so the
// same code (or an older one) cannot be used a second time. The conditional
// update also makes two simultaneous requests with one code succeed once.
func (s *AuthService) ConsumeTOTP(userID uint, secret, code string) bool {
	step, ok := MatchTOTPStep(secret, code, time.Now())
	if !ok {
		return false
	}
	res := database.DB.Model(&models.User{}).
		Where("id = ? AND totp_last_step < ?", userID, step).
		Update("totp_last_step", step)
	return res.Error == nil && res.RowsAffected == 1
}

// IssueWSTicket returns a 30-second JWT accepted only by the WebSocket upgrade endpoints.
func (s *AuthService) IssueWSTicket(userID uint, username, role string) (string, error) {
	claims := Claims{
		UserID:     userID,
		Username:   username,
		GlobalRole: role,
		Purpose:    "ws",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(30 * time.Second)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// IssueMediaTicket returns a 5-minute JWT accepted only by the attachment download endpoint.
func (s *AuthService) IssueMediaTicket(userID uint, username, role string) (string, error) {
	claims := Claims{
		UserID:     userID,
		Username:   username,
		GlobalRole: role,
		Purpose:    "media",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

func (s *AuthService) parseToken(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return s.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ParseAccessClaimsLenient parses an access token without validating expiry.
// Used by the Logout handler to identify the user even when the token has just expired.
func (s *AuthService) ParseAccessClaimsLenient(tokenStr string) (*Claims, error) {
	parser := jwt.NewParser(jwt.WithoutClaimsValidation())
	token, err := parser.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, ErrInvalidToken
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || claims.Purpose != "" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ValidateToken validates a normal access token; rejects purpose-limited tickets.
func (s *AuthService) ValidateToken(tokenStr string) (*Claims, error) {
	claims, err := s.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ValidateRefreshToken validates a refresh token; rejects access tokens or other purpose-limited tokens.
func (s *AuthService) ValidateRefreshToken(tokenStr string) (*Claims, error) {
	claims, err := s.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "refresh" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ValidateMFAToken validates a short-lived MFA challenge token; rejects any other token type.
func (s *AuthService) ValidateMFAToken(tokenStr string) (*Claims, error) {
	claims, err := s.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "mfa" || !claims.MFAPending {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ValidateWSTicket validates a short-lived WebSocket ticket.
func (s *AuthService) ValidateWSTicket(tokenStr string) (*Claims, error) {
	claims, err := s.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "ws" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// IssuePasskeyChallenge issues a 5-minute JWT carrying the serialized WebAuthn SessionData.
// purpose must be "passkey_reg" (registration) or "passkey_auth" (authentication).
// userID may be 0 for passkey_auth tokens when the user is not yet known.
func (s *AuthService) IssuePasskeyChallenge(userID uint, purpose, sessionJSON string) (string, error) {
	claims := Claims{
		UserID:         userID,
		Purpose:        purpose,
		PasskeySession: sessionJSON,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(5 * time.Minute)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(s.secret)
}

// ValidatePasskeyChallenge validates a passkey challenge token and checks the purpose.
func (s *AuthService) ValidatePasskeyChallenge(tokenStr, purpose string) (*Claims, error) {
	claims, err := s.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != purpose {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// ValidateMediaTicket validates a short-lived media download ticket.
func (s *AuthService) ValidateMediaTicket(tokenStr string) (*Claims, error) {
	claims, err := s.parseToken(tokenStr)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "media" {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
