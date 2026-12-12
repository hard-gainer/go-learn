package domain

import (
	"errors"
	"time"
)

var ErrInvalidReportRange = errors.New("report start date must not be after end date")

func ValidateReportRange(from, to time.Time) error {
	if from.Format(time.DateOnly) > to.Format(time.DateOnly) {
		return ErrInvalidReportRange
	}
	return nil
}
