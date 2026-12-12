package domain

type ImportSummary struct {
	Accepted int64
	Rejected int64
	Errors   []ImportFailure
}

type ImportFailure struct {
	Index int
	Err   error
}
