// Package sim is the numerical core of OutbreakScope: models, solvers, simulators and fitting.
// It has no dependency on any UI or operating-system API, so it can be tested and benchmarked on its own.
package sim

// ParamErrorCode says what is wrong with a user-supplied value.
type ParamErrorCode string

// The possible problems with a user-supplied value.
const (
	CodeNotANumber          ParamErrorCode = "not_a_number"
	CodeOutOfRange          ParamErrorCode = "out_of_range"
	CodeNotInteger          ParamErrorCode = "not_integer"
	CodeTooStiff            ParamErrorCode = "too_stiff"
	CodeUnsupportedForModel ParamErrorCode = "unsupported_for_model"
	CodeBadInterval         ParamErrorCode = "bad_interval"
)

// ParamError is a user-supplied value that cannot be used; bad input never produces silent garbage.
type ParamError struct {
	Field   string         `json:"field"`
	Code    ParamErrorCode `json:"code"`
	Message string         `json:"message"`
}

// Error implements the error interface.
func (e *ParamError) Error() string { return e.Message }

// newParamError builds a ParamError.
func newParamError(field string, code ParamErrorCode, message string) *ParamError {
	return &ParamError{Field: field, Code: code, Message: message}
}

// NumericalError means the integration itself went wrong (NaN, large negative values, event cap).
type NumericalError struct {
	Message string
}

// Error implements the error interface.
func (e *NumericalError) Error() string { return e.Message }
