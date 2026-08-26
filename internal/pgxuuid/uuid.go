// Package pgxuuid registers the standard library uuid package with pgx.
package pgxuuid

import (
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"
)

type wrappedUUID uuid.UUID

func (u *wrappedUUID) ScanUUID(v pgtype.UUID) error {
	if !v.Valid {
		return fmt.Errorf("cannot scan NULL into *uuid.UUID")
	}
	*u = v.Bytes
	return nil
}

func (u wrappedUUID) UUIDValue() (pgtype.UUID, error) {
	return pgtype.UUID{Bytes: [16]byte(u), Valid: true}, nil
}

type wrapUUIDEncodePlan struct {
	next pgtype.EncodePlan
}

func (plan *wrapUUIDEncodePlan) SetNext(next pgtype.EncodePlan) { plan.next = next }

func (plan *wrapUUIDEncodePlan) Encode(value any, buf []byte) (newBuf []byte, err error) {
	return plan.next.Encode(wrappedUUID(value.(uuid.UUID)), buf)
}

func tryWrapUUIDEncodePlan(value any) (plan pgtype.WrappedEncodePlanNextSetter, nextValue any, ok bool) {
	if v, ok := value.(uuid.UUID); ok {
		return &wrapUUIDEncodePlan{}, wrappedUUID(v), true
	}
	return nil, nil, false
}

type wrapUUIDScanPlan struct {
	next pgtype.ScanPlan
}

func (plan *wrapUUIDScanPlan) SetNext(next pgtype.ScanPlan) { plan.next = next }

func (plan *wrapUUIDScanPlan) Scan(src []byte, dst any) error {
	return plan.next.Scan(src, (*wrappedUUID)(dst.(*uuid.UUID)))
}

func tryWrapUUIDScanPlan(target any) (plan pgtype.WrappedScanPlanNextSetter, nextDst any, ok bool) {
	if v, ok := target.(*uuid.UUID); ok {
		return &wrapUUIDScanPlan{}, (*wrappedUUID)(v), true
	}
	return nil, nil, false
}

type codec struct {
	pgtype.UUIDCodec
}

func (codec) DecodeValue(tm *pgtype.Map, oid uint32, format int16, src []byte) (any, error) {
	if src == nil {
		return nil, nil
	}
	var target uuid.UUID
	scanPlan := tm.PlanScan(oid, format, &target)
	if scanPlan == nil {
		return nil, fmt.Errorf("PlanScan did not find a plan")
	}
	if err := scanPlan.Scan(src, &target); err != nil {
		return nil, err
	}
	return target, nil
}

// Register registers stdlib uuid.UUID with a pgtype.Map.
func Register(tm *pgtype.Map) {
	tm.TryWrapEncodePlanFuncs = append([]pgtype.TryWrapEncodePlanFunc{tryWrapUUIDEncodePlan}, tm.TryWrapEncodePlanFuncs...)
	tm.TryWrapScanPlanFuncs = append([]pgtype.TryWrapScanPlanFunc{tryWrapUUIDScanPlan}, tm.TryWrapScanPlanFuncs...)
	tm.RegisterType(&pgtype.Type{
		Name:  "uuid",
		OID:   pgtype.UUIDOID,
		Codec: codec{},
	})
}
