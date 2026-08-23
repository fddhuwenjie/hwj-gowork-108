package httpx

import (
	"net/http"

	"hwj-gowork-108/internal/service"
)

// 鱼群批次 handlers

func (h *Handlers) registerBatch(w http.ResponseWriter, r *http.Request) {
	var in service.RegisterBatchInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	b, err := h.Batch.Register(r.Context(), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, b)
}

func (h *Handlers) listBatches(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	q := r.URL.Query()
	out, err := h.Batch.List(r.Context(), q.Get("farm_id"), q.Get("status"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

func (h *Handlers) getBatch(w http.ResponseWriter, r *http.Request) {
	b, err := h.Batch.Get(r.Context(), PathID(r, "id"))
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, b)
}

func (h *Handlers) stockBatch(w http.ResponseWriter, r *http.Request) {
	var in service.StockBatchInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	c, err := h.Batch.Stock(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, c)
}

func (h *Handlers) closeBatch(w http.ResponseWriter, r *http.Request) {
	var in service.CloseBatchInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	if err := h.Batch.Close(r.Context(), PathID(r, "id"), in); err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, map[string]string{"status": "closed"})
}

// 投喂 handlers

func (h *Handlers) recordFeeding(w http.ResponseWriter, r *http.Request) {
	var in service.RecordFeedingInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	rec, err := h.Feeding.Record(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, rec)
}

func (h *Handlers) listFeedings(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Feeding.ListByCage(r.Context(), PathID(r, "id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

// 传感器与读数 handlers

func (h *Handlers) registerSensor(w http.ResponseWriter, r *http.Request) {
	var in service.RegisterSensorInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	sensor, err := h.Sensor.RegisterSensor(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, sensor)
}

func (h *Handlers) listSensors(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Sensor.ListSensors(r.Context(), PathID(r, "id"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}

func (h *Handlers) recordReading(w http.ResponseWriter, r *http.Request) {
	var in service.RecordReadingInput
	if err := Decode(r, &in); err != nil {
		Error(w, err)
		return
	}
	rd, err := h.Sensor.RecordReading(r.Context(), PathID(r, "id"), in)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusCreated, rd)
}

func (h *Handlers) listReadings(w http.ResponseWriter, r *http.Request) {
	p, err := ParsePage(r)
	if err != nil {
		Error(w, err)
		return
	}
	out, err := h.Sensor.ListReadings(r.Context(), PathID(r, "id"), r.URL.Query().Get("metric"), p)
	if err != nil {
		Error(w, err)
		return
	}
	JSON(w, http.StatusOK, out)
}
