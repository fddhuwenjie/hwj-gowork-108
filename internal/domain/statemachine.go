package domain

import (
	"fmt"

	"hwj-gowork-108/internal/apperr"
)

// Transitions 状态转换表：键为当前状态，值为允许迁移到的状态集合。
type Transitions map[string][]string

// Can 判断 from→to 是否合法。
func (t Transitions) Can(from, to string) bool {
	for _, s := range t[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Check 校验迁移合法性，非法时返回 409 state_conflict。
func (t Transitions) Check(entity, from, to string) error {
	if t.Can(from, to) {
		return nil
	}
	return apperr.StateConflict(fmt.Sprintf("%s当前状态[%s]不允许迁移到[%s]", entity, from, to))
}

// 各实体的状态转换表，与 docs/02-状态转换表.md 保持一致。

// CageTransitions 网箱状态机。
var CageTransitions = Transitions{
	CagePlanned:      {CageDeployed, CageClosed},
	CageDeployed:     {CageStocked, CageClosed},
	CageStocked:      {CageTransferring, CageClosed},
	CageTransferring: {CageCleared, CageStocked},
	CageCleared:      {CageStocked, CageClosed},
}

// BatchTransitions 鱼群批次状态机。
var BatchTransitions = Transitions{
	BatchRegistered:      {BatchStocked, BatchClosed},
	BatchStocked:         {BatchQuarantined, BatchTransferPending, BatchClosed},
	BatchQuarantined:     {BatchStocked, BatchTransferPending, BatchClosed},
	BatchTransferPending: {BatchInTransit, BatchStocked, BatchClosed},
	BatchInTransit:       {BatchRestocked, BatchClosed},
	BatchRestocked:       {BatchTransferPending, BatchClosed},
}

// SamplingPlanTransitions 采样计划状态机。
var SamplingPlanTransitions = Transitions{
	PlanScheduled: {PlanCollected, PlanExpired, PlanCancelled},
}

// SampleTransitions 样本状态机。
var SampleTransitions = Transitions{
	SampleCollected: {SampleInTransit, SampleReceived, SampleExpired},
	SampleInTransit: {SampleInTransit, SampleReceived, SampleExpired},
	SampleReceived:  {SampleResulted},
	SampleResulted:  {},
}

// RoundTransitions 判定轮次状态机。
var RoundTransitions = Transitions{
	RoundPending:  {RoundResulted},
	RoundResulted: {},
}

// QuarantineTransitions 隔离记录状态机。
var QuarantineTransitions = Transitions{
	QuarantineActive: {QuarantineReleased, QuarantineOverdue},
}

// DisinfectionTransitions 消毒批次状态机。
var DisinfectionTransitions = Transitions{
	DisinfectionActive: {DisinfectionClosed, DisinfectionExpired},
}

// TransferTransitions 转场申请状态机。
var TransferTransitions = Transitions{
	TransferPending:   {TransferApproved, TransferRejected, TransferCancelled},
	TransferApproved:  {TransferInTransit, TransferCancelled},
	TransferInTransit: {TransferCompleted},
}

// PermitTransitions 放养许可状态机。
var PermitTransitions = Transitions{
	PermitIssued: {PermitUsed, PermitExpired, PermitRevoked},
}

// RuleTransitions 判定规则版本状态机。
var RuleTransitions = Transitions{
	RuleDraft:  {RuleActive},
	RuleActive: {RuleRetired},
}
