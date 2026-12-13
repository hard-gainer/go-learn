package service

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ledger/internal/domain"
)

var csvHeader = []string{"amount", "category", "description", "date"}

func (s *ledger) ImportCSV(ctx context.Context, raw []byte) (domain.ImportSummary, error) {
	if !utf8.Valid(raw) {
		return domain.ImportSummary{}, &ValidationError{err: errors.New("CSV must use UTF-8")}
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))))
	header, err := reader.Read()
	if err != nil {
		return domain.ImportSummary{}, &ValidationError{err: errors.New("CSV header is missing or invalid")}
	}
	columns := make(map[string]int, len(header))
	for index, name := range header {
		name = strings.ToLower(strings.TrimSpace(name))
		if _, duplicate := columns[name]; duplicate {
			return domain.ImportSummary{}, &ValidationError{err: errors.New("CSV header contains duplicate column names")}
		}
		columns[name] = index
	}
	for _, name := range csvHeader {
		if _, exists := columns[name]; !exists {
			return domain.ImportSummary{}, &ValidationError{err: fmt.Errorf("CSV header is missing %q", name)}
		}
	}

	var transactions []domain.Transaction
	var lines []int
	var failures []domain.ImportFailure
	const maxRows = 2000
	for count := 0; ; count++ {
		if err := ctx.Err(); err != nil {
			return domain.ImportSummary{}, err
		}
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if count == maxRows {
			return domain.ImportSummary{}, &ValidationError{err: fmt.Errorf("CSV must contain at most %d records", maxRows)}
		}
		if err != nil {
			var invalid *csv.ParseError
			if !errors.As(err, &invalid) {
				return domain.ImportSummary{}, &ValidationError{err: errors.New("invalid CSV record")}
			}
			failures = append(failures, domain.ImportFailure{Index: invalid.StartLine, Err: invalid.Err})
			continue
		}
		line, _ := reader.FieldPos(0)
		amount, err := strconv.ParseFloat(strings.TrimSpace(record[columns["amount"]]), 64)
		if err != nil {
			failures = append(failures, domain.ImportFailure{Index: line, Err: errors.New("invalid amount")})
			continue
		}
		date, err := domain.ParseTransactionDate(strings.TrimSpace(record[columns["date"]]))
		if err != nil {
			failures = append(failures, domain.ImportFailure{Index: line, Err: err})
			continue
		}
		lines = append(lines, line)
		transactions = append(transactions, domain.Transaction{
			Amount: amount, Category: record[columns["category"]],
			Description: record[columns["description"]], Date: date,
		})
	}

	for i := range failures {
		failures[i].Err = &ValidationError{err: failures[i].Err}
	}
	summary, err := s.ImportTransactions(ctx, transactions, 4)
	if err != nil {
		return domain.ImportSummary{}, err
	}
	for _, failure := range summary.Errors {
		failures = append(failures, domain.ImportFailure{Index: lines[failure.Index], Err: failure.Err})
	}
	slices.SortFunc(failures, func(a, b domain.ImportFailure) int { return cmp.Compare(a.Index, b.Index) })
	summary.Rejected = int64(len(failures))
	summary.Errors = failures
	return summary, nil
}

func (s *ledger) ExportCSV(ctx context.Context) ([]byte, error) {
	transactions, err := s.ListTransactions(ctx)
	if err != nil {
		return nil, err
	}
	var data bytes.Buffer
	writer := csv.NewWriter(&data)
	if err := writer.Write(csvHeader); err != nil {
		return nil, err
	}
	for _, tx := range transactions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := writer.Write([]string{
			strconv.FormatFloat(tx.Amount, 'f', 2, 64), tx.Category, tx.Description, tx.Date.Format(time.DateOnly),
		}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return data.Bytes(), writer.Error()
}
