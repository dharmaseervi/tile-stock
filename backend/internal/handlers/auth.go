package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct{ DB *sqlx.DB }

// sessionExpiry must match issueToken's exp duration so both stay in sync.
const sessionExpiry = 30 * 24 * time.Hour

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return fmt.Sprintf("%x", h)
}

// dummyHash is compared against when no user matches, so a wrong email and a
// wrong password take the same time and can't be told apart.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

// createSession records the token AuthRequired will look for. Shared with the
// invite flow, which issues tokens too.
func createSession(db *sqlx.DB, userID, orgID, token string) error {
	_, err := db.Exec(`
		INSERT INTO sessions (user_id, org_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4)
	`, userID, orgID, hashToken(token), time.Now().Add(sessionExpiry))
	return err
}

type signupReq struct {
	// Optional: shop details are collected after signup (PUT /org).
	OrgName  string `json:"org_name"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

func (h *AuthHandler) Signup(c *gin.Context) {
	var req signupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "hashing failed"})
		return
	}

	tx := h.DB.MustBegin()
	orgID := uuid.NewString()
	tx.MustExec(`INSERT INTO orgs (id, name) VALUES ($1, $2)`, orgID, strings.TrimSpace(req.OrgName))

	userID := uuid.NewString()
	_, err = tx.Exec(
		`INSERT INTO users (id, org_id, email, password_hash, role) VALUES ($1,$2,$3,$4,'owner')`,
		userID, orgID, req.Email, string(hash),
	)
	if err != nil {
		tx.Rollback()
		c.JSON(http.StatusConflict, gin.H{"error": "email already in use"})
		return
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "signup failed"})
		return
	}

	token, err := issueToken(userID, orgID, "owner")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token issue failed"})
		return
	}

	if err := createSession(h.DB, userID, orgID, token); err != nil {
		// Without a session row every request would 401, so don't hand back
		// a token that cannot work.
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not start session"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"token": token})
}

type loginReq struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	var user struct {
		ID           string `db:"id"`
		OrgID        string `db:"org_id"`
		PasswordHash string `db:"password_hash"`
		Role         string `db:"role"`
	}
	err := h.DB.Get(&user, `SELECT id, org_id, password_hash, role FROM users WHERE email=$1`, req.Email)
	if err != nil {
		// Spend the same time as a real comparison would.
		bcrypt.CompareHashAndPassword(dummyHash, []byte(req.Password))
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}

	token, err := issueToken(user.ID, user.OrgID, user.Role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token issue failed"})
		return
	}

	if err := createSession(h.DB, user.ID, user.OrgID, token); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not start session"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"token": token})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	raw := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if raw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no token"})
		return
	}
	_, err := h.DB.Exec(`
		UPDATE sessions SET revoked_at = NOW()
		WHERE token_hash = $1
	`, hashToken(raw))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "logout failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

func issueToken(userID, orgID, role string) (string, error) {
	// jti makes every token distinct. Without it, signing in twice inside
	// the same second produced a byte-identical token — exp is in whole
	// seconds — and the second session row collided on token_hash, so the
	// login failed outright.
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	claims := jwt.MapClaims{
		"user_id": userID,
		"org_id":  orgID,
		"role":    role,
		"jti":     hex.EncodeToString(nonce),
		"iat":     time.Now().Unix(),
		"exp":     time.Now().Add(sessionExpiry).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(os.Getenv("JWT_SECRET")))
}
