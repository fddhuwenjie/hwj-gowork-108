package service

import (
	"context"

	"hwj-gowork-108/internal/apperr"
	"hwj-gowork-108/internal/domain"
	"hwj-gowork-108/internal/repo"
)

// SensorService 水质传感器与读数服务（读数不可变）。
type SensorService struct{ Base }

// RegisterSensorInput 传感器安装入参。
type RegisterSensorInput struct {
	Code   string `json:"code"`
	Model  string `json:"model"`
	Metric string `json:"metric"`
}

// RegisterSensor 在网箱上安装传感器。
func (s *SensorService) RegisterSensor(ctx context.Context, cageID string, in RegisterSensorInput) (*domain.Sensor, error) {
	if in.Code == "" || !domain.ValidMetric(in.Metric) {
		return nil, apperr.BadRequest("传感器编号必填且指标非法")
	}
	sensor := &domain.Sensor{
		ID: domain.NewID(), CageID: cageID, Code: in.Code, Model: in.Model, Metric: in.Metric,
		Status: domain.SensorActive, InstalledAt: s.now(), Version: 1,
	}
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		if _, err := r.Cages.Get(ctx, cageID); err != nil {
			return err
		}
		return r.Sensors.Create(ctx, sensor)
	})
	if err != nil {
		return nil, err
	}
	return sensor, nil
}

// ListSensors 分页查询网箱传感器。
func (s *SensorService) ListSensors(ctx context.Context, cageID string, p domain.Page) (domain.Paged[domain.Sensor], error) {
	var out domain.Paged[domain.Sensor]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Sensors.ListByCage(ctx, cageID, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(s domain.Sensor) string { return s.ID })
		return nil
	})
	return out, err
}

// RecordReadingInput 读数上报入参。
type RecordReadingInput struct {
	Value      float64 `json:"value"`
	MeasuredAt int64   `json:"measured_at"`
}

// RecordReading 记录水质读数；传感器指标即读数指标。
func (s *SensorService) RecordReading(ctx context.Context, sensorID string, in RecordReadingInput) (*domain.SensorReading, error) {
	var rd *domain.SensorReading
	err := s.UoW.Within(ctx, func(ctx context.Context, r *repo.Repos) error {
		sensor, err := r.Sensors.Get(ctx, sensorID)
		if err != nil {
			return err
		}
		if sensor.Status != domain.SensorActive {
			return apperr.StateConflict("传感器已停用")
		}
		measuredAt := in.MeasuredAt
		if measuredAt == 0 {
			measuredAt = s.now()
		}
		rd = &domain.SensorReading{
			ID: domain.NewID(), SensorID: sensorID, CageID: sensor.CageID, Metric: sensor.Metric,
			Value: in.Value, MeasuredAt: measuredAt, CreatedAt: s.now(),
		}
		return r.Readings.Insert(ctx, rd)
	})
	if err != nil {
		return nil, err
	}
	return rd, nil
}

// ListReadings 分页查询读数（可按指标过滤）。
func (s *SensorService) ListReadings(ctx context.Context, cageID, metric string, p domain.Page) (domain.Paged[domain.SensorReading], error) {
	var out domain.Paged[domain.SensorReading]
	err := s.UoW.Read(ctx, func(ctx context.Context, r *repo.Repos) error {
		items, err := r.Readings.ListByCage(ctx, cageID, metric, p)
		if err != nil {
			return err
		}
		out = domain.NewPaged(items, p.Limit, func(rd domain.SensorReading) string { return rd.ID })
		return nil
	})
	return out, err
}
