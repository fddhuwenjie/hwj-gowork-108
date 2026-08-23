package httpx

import (
	"net/http"
)

// 审计 handlers

func (h *Handlers) listAuditEvents(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	q := r.URL.Query()
	out, err := h.Audit.List(r.Context(), q.Get("entity_type"), q.Get("entity_id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

// 报表查询 handlers

// 临近转场仍未取得许可的批次
func (h *Handlers) qTransfersWithoutPermit(w http.ResponseWriter, r *http.Request) {
	within, err := QueryInt(r, "within_hours", 48)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Query.TransfersWithoutPermit(r.Context(), within)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

// 海域风险排序
func (h *Handlers) qSeaAreaRiskRanking(w http.ResponseWriter, r *http.Request) {
	out, err := h.Query.SeaAreaRiskRanking(r.Context())
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

// 连续水质恶化网箱
func (h *Handlers) qCagesWaterDeterioration(w http.ResponseWriter, r *http.Request) {
	window, err := QueryInt(r, "window", 6)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Query.CagesWaterDeterioration(r.Context(), r.URL.Query().Get("metric"), window)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

// 重复阳性批次
func (h *Handlers) qBatchesRepeatedPositive(w http.ResponseWriter, r *http.Request) {
	minCount, err := QueryInt(r, "min_count", 2)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Query.BatchesRepeatedPositive(r.Context(), minCount)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

// 消毒即将到期设备
func (h *Handlers) qEquipmentDisinfectionExpiring(w http.ResponseWriter, r *http.Request) {
	within, err := QueryInt(r, "within_hours", 72)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Query.EquipmentDisinfectionExpiring(r.Context(), within)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

// 库存不守恒审计
func (h *Handlers) qInventoryAudit(w http.ResponseWriter, r *http.Request) {
	out, err := h.Query.InventoryAudit(r.Context())
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}
