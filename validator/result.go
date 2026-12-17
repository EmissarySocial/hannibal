package validator

// Result indicates the outcome of a validation attempt
type Result string

// ResultValid indicates that the current Validator has successfully validated the HTTP request
const ResultValid Result = "VALID"

// ResultInvalid indicates that the current Validator can say with certainty that the HTTP request is invalid
const ResultInvalid Result = "INVALID"

// ResultAccepted indicates that the current Validator has taken the HTTP request for later work,
// so the router stops and the application answers 202 Accepted without handling it
const ResultAccepted Result = "ACCEPTED"

// ResultUnknown indicates that the current Validator cannot say that the HTTP request is valid or invalid
const ResultUnknown Result = "UNKNOWN"

// ResultError indicates that the current Validator encountered an error while attempting to validate the HTTP request
const ResultError Result = "ERROR"
