package identity

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const MaxRosterRows = 100

type ImportRow struct {
	RowNo  int         `json:"rowNo"`
	Result *Enrollment `json:"result,omitempty"`
	Reason string      `json:"reason,omitempty"`
}

type rosterRow struct {
	input StudentInput
	ImportRow
}

func readRoster(data []byte) ([]rosterRow, error) {
	if !utf8.Valid(data) {
		return nil, ErrMemberInput
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil || len(header) != 2 || header[0] != "login" || header[1] != "name" {
		return nil, ErrMemberInput
	}
	result := []rosterRow{}
	seen := make(map[string]bool)
	for {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil || len(result) == MaxRosterRows {
			return nil, ErrMemberInput
		}
		line, _ := reader.FieldPos(0)
		row := rosterRow{ImportRow: ImportRow{RowNo: line}}
		if len(fields) != 2 {
			row.Reason = "INVALID_ROW"
		} else {
			row.input, row.Reason = normalizeStudent(StudentInput{Login: fields[0], Name: fields[1]})
			if row.Reason == "" {
				if seen[row.input.Login] {
					row.Reason = "DUPLICATE_ROW"
				}
				seen[row.input.Login] = true
			}
		}
		result = append(result, row)
	}
}

func (s *Service) ImportStudents(ctx context.Context, actor, course int64, data []byte) ([]ImportRow, error) {
	if err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		return requireCourseTeacher(ctx, tx, actor, course)
	}); err != nil {
		return nil, err
	}
	rows, err := readRoster(data)
	if err != nil {
		return nil, err
	}
	report := make([]ImportRow, 0, len(rows))
	for _, row := range rows {
		if row.Reason == "" {
			result, err := s.EnrollStudent(ctx, actor, course, row.input)
			switch {
			case errors.Is(err, ErrMemberConflict):
				row.Reason = "IDENTITY_CONFLICT"
			case err != nil:
				return nil, err
			default:
				row.Result = &result
			}
		}
		report = append(report, row.ImportRow)
	}
	return report, nil
}
