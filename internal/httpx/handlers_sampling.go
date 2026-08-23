package httpx

import (
	"net/http"

	"hwj-gowork-108/internal/service"
)

// 判定规则版本 handlers

func (h *Handlers) createRule(w http.ResponseWriter, r *http.Request) {
	var in service.CreateRuleInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	rv, err := h.Rule.Create(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, rv)
}

func (h *Handlers) activateRule(w http.ResponseWriter, r *http.Request) {
	rv, err := h.Rule.Activate(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, rv)
}

func (h *Handlers) listRules(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Rule.List(r.Context(), r.URL.Query().Get("code"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

// 采样 handlers

func (h *Handlers) createPlan(w http.ResponseWriter, r *http.Request) {
	var in service.CreatePlanInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	plan, err := h.Sampling.CreatePlan(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, plan)
}

func (h *Handlers) listPlans(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Sampling.ListPlans(r.Context(), r.URL.Query().Get("cage_id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

func (h *Handlers) collectSample(w http.ResponseWriter, r *http.Request) {
	var in service.CollectInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	in.IdempotencyKey = IdemKey(r, in.IdempotencyKey)
	sample, replayed, err := h.Sampling.Collect(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	if replayed {
		w.Header().Set("X-Idempotent-Replay", "true")
	}
	JSON(w, http.StatusCreated, sample)
}

func (h *Handlers) addSampleHandover(w http.ResponseWriter, r *http.Request) {
	var in service.HandoverInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	in.IdempotencyKey = IdemKey(r, in.IdempotencyKey)
	ho, replayed, err := h.Sampling.AddHandover(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	if replayed {
		w.Header().Set("X-Idempotent-Replay", "true")
	}
	JSON(w, http.StatusCreated, ho)
}

func (h *Handlers) listSampleHandovers(w http.ResponseWriter, r *http.Request) {
	out, err := h.Sampling.ListHandovers(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *Handlers) receiveSample(w http.ResponseWriter, r *http.Request) {
	round, err := h.Sampling.Receive(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, round)
}

// 判定 handlers

func (h *Handlers) submitResult(w http.ResponseWriter, r *http.Request) {
	var in service.SubmitResultInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	res, err := h.Determination.SubmitResult(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, res)
}

func (h *Handlers) closeResult(w http.ResponseWriter, r *http.Request) {
	var in service.CloseResultInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	res, err := h.Determination.CloseResult(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, res)
}

func (h *Handlers) listBatchResults(w http.ResponseWriter, r *http.Request) {
	out, err := h.Determination.ListByBatch(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]any{"items": out})
}

// 隔离 handlers

func (h *Handlers) createZone(w http.ResponseWriter, r *http.Request) {
	var in service.CreateZoneInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	z, err := h.Quarantine.CreateZone(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, z)
}

func (h *Handlers) quarantineBatch(w http.ResponseWriter, r *http.Request) {
	var in service.QuarantineBatchInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	rec, err := h.Quarantine.QuarantineBatch(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, rec)
}

func (h *Handlers) releaseQuarantine(w http.ResponseWriter, r *http.Request) {
	var in service.VersionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	rec, err := h.Quarantine.Release(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, rec)
}

func (h *Handlers) listQuarantines(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Quarantine.List(r.Context(), r.URL.Query().Get("batch_id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

// 消毒 handlers

func (h *Handlers) createDisinfection(w http.ResponseWriter, r *http.Request) {
	var in service.CreateDisinfectionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	in.IdempotencyKey = IdemKey(r, in.IdempotencyKey)
	d, replayed, err := h.Disinfection.Create(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	if replayed {
		w.Header().Set("X-Idempotent-Replay", "true")
	}
	JSON(w, http.StatusCreated, d)
}

func (h *Handlers) closeDisinfection(w http.ResponseWriter, r *http.Request) {
	var in service.VersionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	d, err := h.Disinfection.Close(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, d)
}

func (h *Handlers) listDisinfections(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	q := r.URL.Query()
	out, err := h.Disinfection.List(r.Context(), q.Get("target_type"), q.Get("status"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}
