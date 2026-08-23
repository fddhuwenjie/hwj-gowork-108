package httpx

import (
	"net/http"

	"hwj-gowork-108/internal/service"
)

// 转场 handlers

func (h *Handlers) createTransfer(w http.ResponseWriter, r *http.Request) {
	var in service.CreateTransferInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	t, err := h.Transfer.Create(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, t)
}

func (h *Handlers) approveTransfer(w http.ResponseWriter, r *http.Request) {
	var in service.VersionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	t, err := h.Transfer.Approve(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, t)
}

func (h *Handlers) rejectTransfer(w http.ResponseWriter, r *http.Request) {
	var in service.VersionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	t, err := h.Transfer.Reject(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, t)
}

func (h *Handlers) cancelTransfer(w http.ResponseWriter, r *http.Request) {
	var in service.VersionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	t, err := h.Transfer.Cancel(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, t)
}

func (h *Handlers) addTransferHandover(w http.ResponseWriter, r *http.Request) {
	var in service.TransferHandoverInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	ho, err := h.Transfer.AddHandover(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, ho)
}

func (h *Handlers) listTransferHandovers(w http.ResponseWriter, r *http.Request) {
	out, err := h.Transfer.ListHandovers(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *Handlers) listTransfers(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	q := r.URL.Query()
	out, err := h.Transfer.List(r.Context(), q.Get("batch_id"), q.Get("status"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

func (h *Handlers) getTransfer(w http.ResponseWriter, r *http.Request) {
	t, err := h.Transfer.Get(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, t)
}

// 放养许可 handlers

func (h *Handlers) issuePermit(w http.ResponseWriter, r *http.Request) {
	var in service.IssuePermitInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	in.IdempotencyKey = IdemKey(r, in.IdempotencyKey)
	p, replayed, err := h.Permit.Issue(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	if replayed {
		w.Header().Set("X-Idempotent-Replay", "true")
	}
	JSON(w, http.StatusCreated, p)
}

func (h *Handlers) usePermit(w http.ResponseWriter, r *http.Request) {
	p, err := h.Permit.Use(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, p)
}

func (h *Handlers) listPermits(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Permit.List(r.Context(), r.URL.Query().Get("batch_id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}
