package store

import (
	"refinery/src/backend/domain"
)

const reportTemplatesTable = `CREATE TABLE report_templates (
	id TEXT PRIMARY KEY, title TEXT NOT NULL, counts INTEGER NOT NULL,
	missing INTEGER NOT NULL, sample_rows INTEGER NOT NULL
)`

func (s *Store) SaveReportTemplate(t domain.SnapshotReportTemplate) error {
	_, err := s.db.Exec(`INSERT INTO report_templates (id,title,counts,missing,sample_rows)
	VALUES (?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title, counts=excluded.counts,
	missing=excluded.missing, sample_rows=excluded.sample_rows`, t.ID, t.Title, t.Counts, t.Missing, t.SampleRows)
	return err
}

func (s *Store) ListReportTemplates() ([]domain.SnapshotReportTemplate, error) {
	rows, err := s.db.Query(`SELECT id,title,counts,missing,sample_rows FROM report_templates ORDER BY title,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []domain.SnapshotReportTemplate{}
	for rows.Next() {
		var t domain.SnapshotReportTemplate
		if err := rows.Scan(&t.ID, &t.Title, &t.Counts, &t.Missing, &t.SampleRows); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}
