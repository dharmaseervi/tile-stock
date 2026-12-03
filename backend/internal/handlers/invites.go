package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"golang.org/x/crypto/bcrypt"
)

type InviteHandler struct{ DB *sqlx.DB }

type inviteReq struct {
	Email string `json:"email" binding:"required,email"`
	Role  string `json:"role" binding:"omitempty,oneof=staff owner"`
}

// inviteValidity matches the expires_at default in migration 012.
const inviteValidity = 14 * 24 * time.Hour

func (h *InviteHandler) Create(c *gin.Context) {
	orgID := c.GetString("org_id")
	role := c.GetString("role")
	if role != "owner" {
		c.JSON(http.StatusForbidden, gin.H{"error": "only owners can invite staff"})
		return
	}
	var req inviteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Role == "" {
		req.Role = "staff"
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create invite"})
		return
	}
	token := hex.EncodeToString(tokenBytes)

	id := uuid.NewString()
	expiresAt := time.Now().Add(inviteValidity)
	// Re-inviting the same address replaces the outstanding invite.
	_, err := h.DB.Exec(
		`INSERT INTO invites (id, org_id, email, role, token, expires_at) VALUES ($1,$2,$3,$4,$5,$6)
		 ON CONFLICT (org_id, email)
		 DO UPDATE SET token=$5, role=$4, expires_at=$6, accepted_at=NULL`,
		id, orgID, req.Email, req.Role, token, expiresAt,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create invite"})
		return
	}

	frontendURL := os.Getenv("FRONTEND_URL")
	inviteLink := frontendURL + "/accept-invite?token=" + token
	c.JSON(http.StatusCreated, gin.H{"invite_link": inviteLink, "token": token})
}

type acceptInviteReq struct {
	Token    string `json:"token" binding:"required"`
	Password string `json:"password" binding:"required,min=8"`
}

func (h *InviteHandler) Accept(c *gin.Context) {
	var req acceptInviteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var invite struct {
		ID         string     `db:"id"`
		OrgID      string     `db:"org_id"`
		Email      string     `db:"email"`
		Role       string     `db:"role"`
		AcceptedAt *time.Time `db:"accepted_at"`
		ExpiresAt  *time.Time `db:"expires_at"`
	}
	err := h.DB.Get(&invite, `SELECT id, org_id, email, role, accepted_at, expires_at FROM invites WHERE token=$1`, req.Token)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "invite not found or expired"})
		return
	}
	if invite.AcceptedAt != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "invite already accepted"})
		return
	}
	if invite.ExpiresAt != nil && time.Now().After(*invite.ExpiresAt) {
		c.JSON(http.StatusGone, gin.H{"error": "this invite has expired — ask the owner for a new link"})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "hashing failed"})
		return
	}
	userID := uuid.NewString()
	_, err = h.DB.Exec(
		`INSERT INTO users (id, org_id, email, password_hash, role) VALUES ($1,$2,$3,$4,$5)`,
		userID, invite.OrgID, invite.Email, string(hash), invite.Role,
	)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
		return
	}

	h.DB.Exec(`UPDATE invites SET accepted_at=now() WHERE id=$1`, invite.ID)

	signed, err := issueToken(userID, invite.OrgID, invite.Role)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "token issue failed"})
		return
	}
	// AuthRequired checks the sessions table, so a token without a session is
	// rejected on the very next request — every invited staff member was
	// locked out until this was recorded.
	if err := createSession(h.DB, userID, invite.OrgID, signed); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not start session"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"token": signed})
}

func (h *InviteHandler) ListStaff(c *gin.Context) {
	orgID := c.GetString("org_id")
	var users []struct {
		ID        string `db:"id" json:"id"`
		Email     string `db:"email" json:"email"`
		Role      string `db:"role" json:"role"`
		CreatedAt string `db:"created_at" json:"created_at"`
	}
	h.DB.Select(&users, `SELECT id, email, role, created_at::text FROM users WHERE org_id=$1 ORDER BY created_at`, orgID)
	c.JSON(http.StatusOK, users)
}
