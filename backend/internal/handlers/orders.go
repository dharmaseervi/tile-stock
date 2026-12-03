package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type OrderHandler struct{ DB *sqlx.DB }

type orderItemInput struct {
	ProductID   string  `json:"product_id" binding:"required"`
	Boxes       float64 `json:"boxes" binding:"required,gt=0"`
	PricePerBox float64 `json:"price_per_box"`
	Notes       string  `json:"notes"`
}

type createOrderReq struct {
	CustomerID string `json:"customer_id"`
	// CustomerName is what the mobile app sends: a typed name, not a picked record.
	CustomerName    string           `json:"customer_name"`
	BranchID        string           `json:"branch_id"`
	DeliveryAddress string           `json:"delivery_address"`
	Notes           string           `json:"notes"`
	Items           []orderItemInput `json:"items" binding:"required,min=1"`
}

// nextChallanNumber allocates the next number for this shop and year, like
// CH-2026-0007. It must run inside the order's transaction: the advisory lock
// is what stops two tills picking the same number, and orders carries a
// UNIQUE (org_id, challan_number) that would otherwise fail the insert.
// Counting rows was the old approach and skipped a number every time one was
// deleted, then collided on the next one.
func nextChallanNumber(tx *sqlx.Tx, orgID string) (string, error) {
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1))`, "challan:"+orgID); err != nil {
		return "", err
	}
	year := time.Now().Year()
	prefix := fmt.Sprintf("CH-%d-", year)

	var highest int
	err := tx.Get(&highest, `
		SELECT COALESCE(MAX(NULLIF(regexp_replace(challan_number, '^CH-[0-9]+-', ''), '')::int), 0)
		FROM orders
		WHERE org_id = $1 AND challan_number ~ ('^' || $2 || '[0-9]+$')
	`, orgID, prefix)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefix, highest+1), nil
}

func (h *OrderHandler) Create(c *gin.Context) {
	orgID := c.GetString("org_id")
	userID := c.GetString("user_id")
	var req createOrderReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// One line per product. Two lines of the same tile used to be checked
	// against stock separately at dispatch, so 6 + 6 boxes both passed with
	// 8 in stock and the ledger went negative.
	type line struct {
		boxes       float64
		pricePerBox float64
		notes       string
	}
	order := []string{}
	merged := map[string]*line{}
	for _, item := range req.Items {
		if l, ok := merged[item.ProductID]; ok {
			l.boxes += item.Boxes
			if l.pricePerBox == 0 {
				l.pricePerBox = item.PricePerBox
			}
			if l.notes == "" {
				l.notes = item.Notes
			}
			continue
		}
		order = append(order, item.ProductID)
		merged[item.ProductID] = &line{boxes: item.Boxes, pricePerBox: item.PricePerBox, notes: item.Notes}
	}

	tx, err := h.DB.Beginx()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create order"})
		return
	}
	defer tx.Rollback()

	// Every product must belong to this shop. Without the check a challan
	// could name another shop's tile, and dispatching it would write a
	// movement against their product.
	var mine int
	if err := tx.Get(&mine,
		`SELECT COUNT(*) FROM products WHERE org_id=$1 AND id = ANY($2)`,
		orgID, pq.Array(order),
	); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create order"})
		return
	}
	if mine != len(order) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "one of these tiles isn't in your catalogue"})
		return
	}

	orderID := uuid.NewString()
	challanNum, err := nextChallanNumber(tx, orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to number this challan"})
		return
	}

	var customerID, branchID interface{}
	if req.CustomerID != "" {
		// Scope it: a customer id from another shop would silently attach
		// this challan to their ledger.
		var id string
		if err := tx.Get(&id, `SELECT id FROM customers WHERE id=$1 AND org_id=$2`, req.CustomerID, orgID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "customer not found"})
			return
		}
		customerID = id
	} else if name := strings.TrimSpace(req.CustomerName); name != "" {
		// Reuse the shop's customer with this name, or start one, so the
		// challan lands in that customer's ledger instead of being dropped.
		var id string
		err := tx.Get(&id, `SELECT id FROM customers WHERE org_id=$1 AND lower(name)=lower($2) ORDER BY created_at LIMIT 1`, orgID, name)
		if err != nil {
			id = uuid.NewString()
			if _, err := tx.Exec(`INSERT INTO customers (id, org_id, name) VALUES ($1,$2,$3)`, id, orgID, name); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save customer"})
				return
			}
		}
		customerID = id
	}
	if req.BranchID != "" {
		var id string
		if err := tx.Get(&id, `SELECT id FROM branches WHERE id=$1 AND org_id=$2`, req.BranchID, orgID); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "branch not found"})
			return
		}
		branchID = id
	}

	_, err = tx.Exec(
		`INSERT INTO orders (id, org_id, customer_id, branch_id, challan_number, delivery_address, notes, created_by)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		orderID, orgID, customerID, branchID, challanNum, req.DeliveryAddress, req.Notes, userID,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create order"})
		return
	}

	for _, productID := range order {
		l := merged[productID]
		_, err := tx.Exec(
			`INSERT INTO order_items (id, order_id, product_id, boxes, price_per_box, notes)
			 VALUES ($1,$2,$3,$4,$5,$6)`,
			uuid.NewString(), orderID, productID, l.boxes, l.pricePerBox, l.notes,
		)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to add order item"})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "order commit failed"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": orderID, "challan_number": challanNum})
}

func (h *OrderHandler) List(c *gin.Context) {
	orgID := c.GetString("org_id")
	var orders []struct {
		ID            string  `db:"id" json:"id"`
		ChallanNumber string  `db:"challan_number" json:"challan_number"`
		Status        string  `db:"status" json:"status"`
		CustomerName  *string `db:"customer_name" json:"customer_name"`
		TotalBoxes    float64 `db:"total_boxes" json:"total_boxes"`
		TotalValue    float64 `db:"total_value" json:"total_value"`
		CreatedAt     string  `db:"created_at" json:"created_at"`
	}
	h.DB.Select(&orders, `
		SELECT o.id, o.challan_number, o.status, cu.name AS customer_name,
			COALESCE(SUM(oi.boxes), 0) AS total_boxes,
			COALESCE(SUM(oi.boxes * oi.price_per_box), 0) AS total_value,
			o.created_at::text
		FROM orders o
		LEFT JOIN customers cu ON cu.id = o.customer_id
		LEFT JOIN order_items oi ON oi.order_id = o.id
		WHERE o.org_id = $1
		GROUP BY o.id, cu.name
		ORDER BY o.created_at DESC
		LIMIT 100
	`, orgID)
	c.JSON(http.StatusOK, orders)
}

func (h *OrderHandler) GetOne(c *gin.Context) {
	orgID := c.GetString("org_id")
	id := c.Param("id")

	var order struct {
		ID              string  `db:"id" json:"id"`
		ChallanNumber   string  `db:"challan_number" json:"challan_number"`
		Status          string  `db:"status" json:"status"`
		CustomerID      *string `db:"customer_id" json:"customer_id"`
		CustomerName    *string `db:"customer_name" json:"customer_name"`
		CustomerPhone   *string `db:"customer_phone" json:"customer_phone"`
		DeliveryAddress *string `db:"delivery_address" json:"delivery_address"`
		Notes           *string `db:"notes" json:"notes"`
		CreatedAt       string  `db:"created_at" json:"created_at"`
	}
	err := h.DB.Get(&order, `
		SELECT o.id, o.challan_number, o.status, o.customer_id, o.delivery_address, o.notes, o.created_at::text,
			cu.name AS customer_name, cu.phone AS customer_phone
		FROM orders o
		LEFT JOIN customers cu ON cu.id = o.customer_id
		WHERE o.id=$1 AND o.org_id=$2
	`, id, orgID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}

	var items []struct {
		ID          string  `db:"id" json:"id"`
		ProductID   string  `db:"product_id" json:"product_id"`
		Brand       string  `db:"brand" json:"brand"`
		SeriesName  string  `db:"series_name" json:"series_name"`
		Size        string  `db:"size" json:"size"`
		Finish      *string `db:"finish" json:"finish"`
		Boxes       float64 `db:"boxes" json:"boxes"`
		PricePerBox float64 `db:"price_per_box" json:"price_per_box"`
		Loaded      bool    `db:"loaded" json:"loaded"`
		Notes       *string `db:"notes" json:"notes"`
	}
	h.DB.Select(&items, `
		SELECT oi.id, oi.product_id, p.brand, p.series_name, p.size, p.finish,
			oi.boxes, oi.price_per_box, oi.loaded, oi.notes
		FROM order_items oi
		JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id=$1
		ORDER BY p.brand, p.series_name
	`, id)

	c.JSON(http.StatusOK, gin.H{"order": order, "items": items})
}

// ToggleLoaded lets workers tick/untick individual line items as they load
func (h *OrderHandler) ToggleLoaded(c *gin.Context) {
	orgID := c.GetString("org_id")
	orderID := c.Param("id")
	itemID := c.Param("item_id")

	var loaded bool
	err := h.DB.Get(&loaded,
		`SELECT oi.loaded FROM order_items oi JOIN orders o ON o.id=oi.order_id
		 WHERE oi.id=$1 AND oi.order_id=$2 AND o.org_id=$3`,
		itemID, orderID, orgID,
	)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "item not found"})
		return
	}
	h.DB.Exec(`UPDATE order_items SET loaded=$1 WHERE id=$2`, !loaded, itemID)
	c.JSON(http.StatusOK, gin.H{"loaded": !loaded})
}

var allowedOrderStatus = map[string]bool{
	"draft": true, "confirmed": true, "dispatched": true, "delivered": true, "cancelled": true,
}

// allowedTransition says which moves make sense. Without it a delivered
// challan could be pushed back to draft and dispatched a second time.
var allowedTransition = map[string][]string{
	"draft":      {"confirmed", "dispatched", "cancelled"},
	"confirmed":  {"draft", "dispatched", "cancelled"},
	"dispatched": {"delivered", "cancelled"},
	"delivered":  {"cancelled"},
	"cancelled":  {},
}

func canMove(from, to string) bool {
	for _, s := range allowedTransition[from] {
		if s == to {
			return true
		}
	}
	return false
}

// stockLeftExpr matches the current_stock view: 'in' and a signed
// 'adjustment' add, 'out' and 'damage' subtract.
const stockLeftExpr = `SUM(CASE
	WHEN m.movement_type = 'in'         THEN m.boxes
	WHEN m.movement_type = 'adjustment' THEN m.boxes
	ELSE -m.boxes
END)`

// UpdateStatus moves a challan along. Dispatching is the step that takes the
// boxes out of stock, so it checks availability, writes the movements and the
// status in one transaction, and refuses to do it twice for the same challan.
// Cancelling a challan that already went out puts the boxes back.
func (h *OrderHandler) UpdateStatus(c *gin.Context) {
	orgID := c.GetString("org_id")
	userID := c.GetString("user_id")
	id := c.Param("id")
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !allowedOrderStatus[req.Status] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unknown status"})
		return
	}

	tx, err := h.DB.Beginx()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update this challan"})
		return
	}
	defer tx.Rollback()

	// Lock the challan so two taps can't both move it.
	var current string
	if err := tx.Get(&current, `SELECT status FROM orders WHERE id=$1 AND org_id=$2 FOR UPDATE`, id, orgID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "challan not found"})
		return
	}
	// Asking for the state it is already in is a no-op, not an error: that is
	// what a double tap looks like.
	if current == req.Status {
		c.JSON(http.StatusOK, gin.H{"status": current})
		return
	}
	if !canMove(current, req.Status) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("A %s challan can't be marked %s.", current, req.Status),
		})
		return
	}

	switch {
	case req.Status == "dispatched":
		if err := dispatchStock(c, tx, orgID, userID, id); err != nil {
			return // dispatchStock has already written the response
		}
	case req.Status == "cancelled" && (current == "dispatched" || current == "delivered"):
		if err := returnStock(tx, orgID, userID, id); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not put the stock back"})
			return
		}
	}

	if _, err := tx.Exec(`UPDATE orders SET status=$1 WHERE id=$2 AND org_id=$3`, req.Status, id, orgID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update this challan"})
		return
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update this challan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": req.Status})
}

// dispatchStock writes the stock-out movements for a challan. It responds on
// the context itself when it refuses, and returns a non-nil error so the
// caller stops.
func dispatchStock(c *gin.Context, tx *sqlx.Tx, orgID, userID, id string) error {
	// Lock the product rows first, in a fixed order, so two challans going
	// out at the same moment can't both read the same "available" figure and
	// both pass. Ordering by id keeps two dispatches from deadlocking.
	if _, err := tx.Exec(`
		SELECT p.id FROM products p
		WHERE p.id IN (SELECT product_id FROM order_items WHERE order_id = $1)
		  AND p.org_id = $2
		ORDER BY p.id
		FOR UPDATE
	`, id, orgID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "dispatch failed"})
		return err
	}

	var items []struct {
		ProductID string  `db:"product_id"`
		Boxes     float64 `db:"boxes"`
		Name      string  `db:"series_name"`
		Available float64 `db:"available"`
	}
	// Sum the lines per product: the availability check has to see the whole
	// challan's demand for a tile, not each line on its own.
	err := tx.Select(&items, `
		SELECT oi.product_id, SUM(oi.boxes) AS boxes, p.series_name,
			COALESCE((
				SELECT `+stockLeftExpr+`
				FROM stock_movements m
				WHERE m.product_id = oi.product_id AND m.org_id = p.org_id
			), 0) AS available
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id AND p.org_id = o.org_id
		WHERE oi.order_id=$1 AND o.org_id=$2
		GROUP BY oi.product_id, p.series_name, p.org_id
	`, id, orgID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "dispatch failed"})
		return err
	}
	if len(items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "this challan has no lines"})
		return errNoLines
	}

	for _, item := range items {
		if item.Available < item.Boxes {
			c.JSON(http.StatusBadRequest, gin.H{
				"error":           fmt.Sprintf("Not enough stock for %s: %g boxes on the challan, %g in stock.", item.Name, item.Boxes, item.Available),
				"product_id":      item.ProductID,
				"available_boxes": item.Available,
			})
			return errShortStock
		}
	}

	ref := "Challan " + id
	for _, item := range items {
		if _, err := tx.Exec(
			`INSERT INTO stock_movements (id, org_id, product_id, movement_type, boxes, reference, created_by)
			 VALUES ($1,$2,$3,'out',$4,$5,$6)`,
			uuid.NewString(), orgID, item.ProductID, item.Boxes, ref, userID,
		); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to record stock movement"})
			return err
		}
	}
	return nil
}

// returnStock puts a cancelled challan's boxes back on the shelf. Cancelling
// after dispatch used to leave the stock permanently short with nothing in
// the ledger to explain it.
func returnStock(tx *sqlx.Tx, orgID, userID, id string) error {
	_, err := tx.Exec(`
		INSERT INTO stock_movements (id, org_id, product_id, movement_type, boxes, reference, reason, created_by)
		SELECT gen_random_uuid(), $2, oi.product_id, 'in', SUM(oi.boxes), $3, 'Challan cancelled', $4
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id AND p.org_id = o.org_id
		WHERE oi.order_id = $1 AND o.org_id = $2
		GROUP BY oi.product_id
	`, id, orgID, "Challan "+id+" cancelled", userID)
	return err
}

var (
	errNoLines    = errors.New("challan has no lines")
	errShortStock = errors.New("not enough stock")
)
