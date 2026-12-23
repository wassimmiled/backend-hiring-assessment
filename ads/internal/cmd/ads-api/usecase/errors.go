package usecase

type sentinelError string

// Error implements the error interface.
func (e sentinelError) Error() string { return string(e) }
