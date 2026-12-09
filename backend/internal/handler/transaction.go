package handler

import (
	"net/http"
	"strconv"

	"fundapp/internal/service/transaction"

	"github.com/gin-gonic/gin"
)

type TransactionHandler struct {
	txSvc *transaction.Service
}

func NewTransactionHandler(txSvc *transaction.Service) *TransactionHandler {
	return &TransactionHandler{txSvc: txSvc}
}

func (h *TransactionHandler) List(c *gin.Context) {
	var f transaction.ListFilter
	if v := c.Query("fund_id"); v != "" {
		id, err := parseUint(v)
		if abortIfErr(c, err) {
			return
		}
		f.FundID = id
	}
	f.Direction = c.Query("direction")
	f.Status = c.Query("status")
	f.FromDate = c.Query("from_date")
	f.ToDate = c.Query("to_date")
	txs, err := h.txSvc.List(c.Request.Context(), f)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, txs)
}

func parseUint(s string) (uint, error) {
	id, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, err
	}
	return uint(id), nil
}

func (h *TransactionHandler) Create(c *gin.Context) {
	var in transaction.CreateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	tx, err := h.txSvc.Create(c.Request.Context(), in)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusCreated, tx)
}

func (h *TransactionHandler) Get(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	tx, err := h.txSvc.Get(c.Request.Context(), id)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, tx)
}

func (h *TransactionHandler) Update(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	var in transaction.UpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	tx, err := h.txSvc.Update(c.Request.Context(), id, in)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, tx)
}

func (h *TransactionHandler) Cancel(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	if abortIfErr(c, h.txSvc.Cancel(c.Request.Context(), id)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *TransactionHandler) Delete(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	if abortIfErr(c, h.txSvc.Delete(c.Request.Context(), id)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *TransactionHandler) Confirm(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	var in transaction.ConfirmInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	tx, err := h.txSvc.Confirm(c.Request.Context(), id, in)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, tx)
}
