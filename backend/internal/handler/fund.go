package handler

import (
	"net/http"
	"strconv"

	"fundapp/internal/service/fund"

	"github.com/gin-gonic/gin"
)

type FundHandler struct {
	fundSvc *fund.Service
}

func NewFundHandler(fundSvc *fund.Service) *FundHandler {
	return &FundHandler{fundSvc: fundSvc}
}

func (h *FundHandler) List(c *gin.Context) {
	includeArchived := c.Query("include_archived") == "true"
	funds, err := h.fundSvc.List(c.Request.Context(), includeArchived)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, funds)
}

func (h *FundHandler) Search(c *gin.Context) {
	code := c.Query("code")
	basic, err := h.fundSvc.SearchByCode(c.Request.Context(), code)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, basic)
}

func (h *FundHandler) Create(c *gin.Context) {
	var in fund.CreateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	f, err := h.fundSvc.Create(c.Request.Context(), in)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusCreated, f)
}

func (h *FundHandler) Get(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	f, err := h.fundSvc.Get(c.Request.Context(), id)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, f)
}

func (h *FundHandler) Update(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	var in fund.UpdateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	f, err := h.fundSvc.Update(c.Request.Context(), id, in)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, f)
}

func (h *FundHandler) Archive(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	if abortIfErr(c, h.fundSvc.Archive(c.Request.Context(), id)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *FundHandler) Restore(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	if abortIfErr(c, h.fundSvc.Restore(c.Request.Context(), id)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *FundHandler) Delete(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	if abortIfErr(c, h.fundSvc.Delete(c.Request.Context(), id)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *FundHandler) RefreshProfile(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	f, err := h.fundSvc.Get(c.Request.Context(), id)
	if abortIfErr(c, err) {
		return
	}
	if abortIfErr(c, h.fundSvc.RefreshProfile(c.Request.Context(), f)) {
		return
	}
	c.JSON(http.StatusOK, f)
}

func parseID(c *gin.Context) (uint, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return 0, err
	}
	return uint(id), nil
}
