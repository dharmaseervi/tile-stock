package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

// resetValidity is deliberately short: a reset link is a password in a URL.
const resetValidity = time.Hour

// newResetToken records a single-use reset token for a user and returns the
// link to put in front of them.
func (h *AuthHandler) newResetToken(userID string) (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)

	// Any older link for this account stops working the moment a new one is
	// issued, so a forwarded email can't be used after the fact.
	if _, err := h.DB.Exec(
		`UPDATE password_resets SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`,
		userID,
	); err != nil {
		return "", err
	}
	if _, err := h.DB.Exec(
		`INSERT INTO password_resets (user_id, token_hash, expires_at) VALUES ($1, $2, $3)`,
		userID, hashToken(token), time.Now().Add(resetValidity),
	); err != nil {
		return "", err
	}

	base := os.Getenv("FRONTEND_URL")
	if base == "" {
		base = "http://localhost:3000"
	}
	return strings.TrimRight(base, "/") + "/reset-password?token=" + token, nil
}

// sendResetEmail mails the link when SMTP is configured. Shops running
// without SMTP still get working resets: the owner hands out a link from
// Settings instead, and this logs the link so it is never simply lost.
func sendResetEmail(to, link string) {
	host := os.Getenv("SMTP_HOST")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	from := os.Getenv("SMTP_FROM")
	if from == "" {
		from = user
	}
	port := os.Getenv("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	if host == "" || from == "" {
		log.Printf("password reset for %s (SMTP not configured): %s", to, link)
		return
	}

	msg := fmt.Sprintf("From: Tiles Stock <%s>\r\nTo: %s\r\nSubject: Reset your Tiles Stock password\r\n"+
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n"+
		"Someone asked to reset the password for this address.\r\n\r\n"+
		"Open this link within the hour to choose a new one:\r\n%s\r\n\r\n"+
		"If it wasn't you, ignore this message — nothing has changed.\r\n",
		from, to, link)

	var auth smtp.Auth
	if user != "" {
		auth = smtp.PlainAuth("", user, pass, host)
	}
	if err := smtp.SendMail(host+":"+port, auth, from, []string{to}, []byte(msg)); err != nil {
		log.Printf("password reset email to %s failed: %v", to, err)
	}
}

type forgotPasswordReq struct {
	Email string `json:"email" binding:"required,email"`
}

// ForgotPassword always answers the same way. Saying "no such account" here
// would turn the form into a way of checking who has one.
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req forgotPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))

	ok := gin.H{"message": "If that address has an account, a reset link is on its way."}

	var userID string
	if err := h.DB.Get(&userID, `SELECT id FROM users WHERE email=$1`, email); err != nil {
		c.JSON(http.StatusOK, ok)
		return
	}
	link, err := h.newResetToken(userID)
	if err != nil {
		log.Printf("reset token for %s failed: %v", email, err)
		c.JSON(http.StatusOK, ok)
		return
	}
	go sendResetEmail(email, link)
	c.JSON(http.StatusOK, ok)
}

type resetPasswordReq struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required,min=8"`
}

// ResetPassword consumes the token, sets the new password and signs every
// device out — including whoever may have had the old password.
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req resetPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	tx, err := h.DB.Beginx()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reset password"})
		return
	}
	defer tx.Rollback()

	var userID string
	err = tx.Get(&userID, `
		SELECT user_id FROM password_resets
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		FOR UPDATE
	`, hashToken(req.Token))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "This reset link has expired or has already been used. Ask for a new one."})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reset password"})
		return
	}
	if _, err := tx.Exec(`UPDATE users SET password_hash=$1 WHERE id=$2`, string(hash), userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reset password"})
		return
	}
	if _, err := tx.Exec(`UPDATE password_resets SET used_at = now() WHERE token_hash = $1`, hashToken(req.Token)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reset password"})
		return
	}
	if _, err := tx.Exec(
		`UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID,
	); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reset password"})
		return
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not reset password"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Password changed. Sign in with the new one."})
}

type changePasswordReq struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required,min=8"`
}

// ChangePassword is the signed-in version. The current password is required
// so a phone left unlocked can't be used to take the account over, and every
// other session is dropped.
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req changePasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.CurrentPassword == req.NewPassword {
		c.JSON(http.StatusBadRequest, gin.H{"error": "The new password is the same as the current one"})
		return
	}
	userID := c.GetString("user_id")

	var current string
	if err := h.DB.Get(&current, `SELECT password_hash FROM users WHERE id=$1`, userID); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "not signed in"})
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(current), []byte(req.CurrentPassword)) != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "That isn't your current password"})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not change password"})
		return
	}
	if _, err := h.DB.Exec(`UPDATE users SET password_hash=$1 WHERE id=$2`, string(hash), userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not change password"})
		return
	}

	// Keep this device signed in, drop the rest.
	raw := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	if _, err := h.DB.Exec(
		`UPDATE sessions SET revoked_at = now()
		 WHERE user_id = $1 AND revoked_at IS NULL AND token_hash <> $2`,
		userID, hashToken(raw),
	); err != nil {
		log.Printf("revoking other sessions for %s failed: %v", userID, err)
	}
	c.JSON(http.StatusOK, gin.H{"message": "Password changed. Other devices have been signed out."})
}

// StaffResetLink lets an owner hand a staff member a new-password link in
// person. Shops here mostly share a counter, and most have no mail server
// wired up, so this is the reset path that always works.
func (h *AuthHandler) StaffResetLink(c *gin.Context) {
	orgID := c.GetString("org_id")
	staffID := c.Param("id")

	var email string
	if err := h.DB.Get(&email, `SELECT email FROM users WHERE id=$1 AND org_id=$2`, staffID, orgID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "no such person in this shop"})
		return
	}
	link, err := h.newResetToken(staffID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create a reset link"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"reset_link": link, "email": email, "expires_in_minutes": int(resetValidity.Minutes())})
}
