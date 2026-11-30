package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

func (s *Store) autoArchiveLocked(report Report) error {
	id := "AUTO-" + report.End.Format("20060102") + "-" + report.Period.Key + "-" + report.Role.Key
	for _, snapshot := range s.data.Snapshots {
		if snapshot.ID == id {
			return nil
		}
	}
	snapshot := makeSnapshot(report, report.GeneratedAt, true, id)
	s.data.Snapshots = append(s.data.Snapshots, snapshot)
	return s.saveLocked()
}

func (s *Store) Archive(periodKey, roleKey string, now time.Time) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	report, err := s.buildReportLocked(periodKey, roleKey, now)
	if err != nil {
		return Snapshot{}, err
	}
	buf := make([]byte, 3)
	_, _ = rand.Read(buf)
	id := "SNAP-" + now.Format("20060102-150405") + "-" + hex.EncodeToString(buf)
	snapshot := makeSnapshot(report, now, false, id)
	s.data.Snapshots = append(s.data.Snapshots, snapshot)
	if err := s.saveLocked(); err != nil {
		return Snapshot{}, err
	}
	return snapshot, nil
}

func makeSnapshot(report Report, capturedAt time.Time, auto bool, id string) Snapshot {
	items := make([]SnapshotItem, 0, len(report.Topics))
	for _, topic := range report.Topics {
		items = append(items, SnapshotItem{
			TopicID: topic.ID, RepresentativeQuestion: topic.RepresentativeQuestion,
			Status: topic.Status, EvidenceCount: topic.EvidenceCount,
			TenantCount: topic.TenantCount, DepartmentCount: topic.DepartmentCount,
			FirstSeen: topic.FirstSeen, LastSeen: topic.LastSeen,
		})
	}
	return Snapshot{
		ID: id, Period: report.Period.Key, PeriodLabel: report.Period.Label,
		Role: report.Role.Key, RoleLabel: report.Role.Label,
		Start: report.Start, End: report.End, CapturedAt: capturedAt, Auto: auto,
		UniqueCount: report.Totals.UniqueCount, ActiveCount: report.Totals.ActiveCount,
		IgnoredCount: report.Totals.IgnoredCount, EvidenceCount: report.Totals.EvidenceCount,
		TenantCount: report.Totals.TenantCount, DepartmentCount: report.Totals.DepartmentCount,
		ReopenedCount: report.Totals.ReopenedCount, Items: items,
	}
}

func (s *Store) seedHistoryIfEmpty() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.data.Snapshots) > 0 {
		return nil
	}
	now := time.Now()
	currentDay := dayStart(now)
	type baseline struct {
		period string
		end    time.Time
	}
	baselines := []baseline{
		{period: "week", end: currentDay.Add(-24 * time.Hour)},
		{period: "month", end: currentDay.Add(-24 * time.Hour)},
	}
	for _, role := range roleDefs {
		for _, item := range baselines {
			period := periodByKey(item.period)
			report, err := s.buildReportLocked(period.Key, role.Key, item.end)
			if err != nil {
				return err
			}
			id := fmt.Sprintf("BASE-%s-%s-%s", item.end.Format("20060102"), period.Key, role.Key)
			snapshot := makeSnapshot(report, item.end, true, id)
			s.data.Snapshots = append(s.data.Snapshots, snapshot)
		}
	}
	return s.saveLocked()
}
