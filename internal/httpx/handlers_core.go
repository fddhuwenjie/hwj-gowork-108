package httpx

import (
	"net/http"

	"hwj-gowork-108/internal/service"
)

// 养殖场 handlers

func (h *Handlers) createFarm(w http.ResponseWriter, r *http.Request) {
	var in service.CreateFarmInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	f, err := h.Farm.Create(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, f)
}

func (h *Handlers) listFarms(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Farm.List(r.Context(), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

func (h *Handlers) getFarm(w http.ResponseWriter, r *http.Request) {
	f, err := h.Farm.Get(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, f)
}

// 海域与风险区 handlers

func (h *Handlers) createSeaArea(w http.ResponseWriter, r *http.Request) {
	var in service.CreateSeaAreaInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	a, err := h.SeaArea.Create(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, a)
}

func (h *Handlers) listSeaAreas(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.SeaArea.List(r.Context(), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

func (h *Handlers) getSeaArea(w http.ResponseWriter, r *http.Request) {
	a, err := h.SeaArea.Get(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, a)
}

func (h *Handlers) updateSeaAreaRisk(w http.ResponseWriter, r *http.Request) {
	var in service.UpdateRiskInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	a, err := h.SeaArea.UpdateRisk(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, a)
}

func (h *Handlers) createRiskZone(w http.ResponseWriter, r *http.Request) {
	var in service.CreateRiskZoneInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	z, err := h.SeaArea.CreateRiskZone(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, z)
}

func (h *Handlers) listRiskZones(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.SeaArea.ListRiskZones(r.Context(), PathID(r, "id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

// 网箱 handlers

func (h *Handlers) deployCage(w http.ResponseWriter, r *http.Request) {
	var in service.DeployCageInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	c, err := h.Cage.Deploy(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, c)
}

func (h *Handlers) listCages(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Cage.List(r.Context(), r.URL.Query().Get("sea_area_id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

func (h *Handlers) getCage(w http.ResponseWriter, r *http.Request) {
	c, err := h.Cage.Get(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, c)
}

func (h *Handlers) clearCage(w http.ResponseWriter, r *http.Request) {
	var in service.VersionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	c, err := h.Cage.ConfirmClear(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, c)
}

func (h *Handlers) closeCage(w http.ResponseWriter, r *http.Request) {
	var in service.VersionInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	c, err := h.Cage.Close(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, c)
}
